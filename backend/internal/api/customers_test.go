package api

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/helpdesk/backend/internal/models"
	"github.com/helpdesk/backend/internal/store"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestNormalizeCustomerEmail(t *testing.T) {
	cases := map[string]string{
		"Alice@Example.com":         "alice@example.com",
		"  alice@example.com ":      "alice@example.com",
		"Alice <Alice@example.com>": "alice@example.com",
	}
	for in, want := range cases {
		if got, ok := normalizeCustomerEmail(in); !ok || got != want {
			t.Errorf("normalize(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
	for _, bad := range []string{"", "alice", "@", "not an email", "alice@"} {
		if _, ok := normalizeCustomerEmail(bad); ok {
			t.Errorf("normalize(%q) should be rejected", bad)
		}
	}
}

func TestFieldHasAddress(t *testing.T) {
	cases := []struct {
		field string
		want  bool
	}{
		{"alice@example.com", true},
		{"ALICE@Example.com", true},
		{`"Alice B" <alice@example.com>`, true},
		{"bob@x.com, Alice <alice@example.com>", true},
		{"malice@example.com", false},
		{"alice@example.com.evil.org", false},
		{"bob@example.com", false},
		// Malformed headers fall back to a whole-token search.
		{"Alice <alice@example.com", true},
		{"Alice <malice@example.com", false},
		{"", false},
	}
	for _, c := range cases {
		if got := fieldHasAddress(c.field, "alice@example.com"); got != c.want {
			t.Errorf("fieldHasAddress(%q) = %v, want %v", c.field, got, c.want)
		}
	}
}

func TestCustomerRoleAndMessages(t *testing.T) {
	const email = "alice@example.com"
	own := models.Ticket{
		Requester: models.Requester{Email: "Alice@Example.com"},
		Messages: []models.Message{
			{From: "Alice <alice@example.com>"},
			{From: "support@acme.test", To: []string{"alice@example.com"}},
			{From: "agent@acme.test", Private: true},
		},
	}
	if got := customerRole(own, email); got != roleRequester {
		t.Fatalf("role = %q", got)
	}
	if got := customerMessageIndexes(own, roleRequester, email, true); len(got) != 3 {
		t.Errorf("requester with notes: %v", got)
	}
	if got := customerMessageIndexes(own, roleRequester, email, false); len(got) != 2 {
		t.Errorf("requester without notes: %v", got)
	}

	other := models.Ticket{
		Requester: models.Requester{Email: "bob@example.com"},
		Messages: []models.Message{
			{From: "bob@example.com", Cc: []string{"Alice <alice@example.com>"}},
			{From: "support@acme.test", To: []string{"bob@example.com"}},
		},
	}
	if got := customerRole(other, email); got != roleParticipant {
		t.Fatalf("role = %q", got)
	}
	if got := customerMessageIndexes(other, roleParticipant, email, true); len(got) != 1 || got[0] != 0 {
		t.Errorf("participant messages: %v", got)
	}

	unrelated := models.Ticket{Requester: models.Requester{Email: "bob@example.com"}, Messages: []models.Message{{From: "bob@example.com"}}}
	if got := customerRole(unrelated, email); got != "" {
		t.Errorf("unrelated role = %q", got)
	}
}

func adminRequest(method, target string, body any) *http.Request {
	var rdr io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rdr = bytes.NewReader(b)
	}
	r := httptest.NewRequest(method, target, rdr)
	claims := &jwtClaims{Sub: "admin-1", Name: "Admin", Role: string(models.RoleAdmin)}
	return r.WithContext(context.WithValue(r.Context(), claimsKey, claims))
}

func TestCustomerEndpointsRequireAdmin(t *testing.T) {
	h := &handlers{}
	agent := &jwtClaims{Sub: "a", Role: string(models.RoleAgent)}
	for name, call := range map[string]func(http.ResponseWriter, *http.Request){
		"lookup": h.customerLookup,
		"export": h.customerExport,
		"erase":  h.customerErase,
	} {
		r := httptest.NewRequest("GET", "/x?email=alice@example.com", strings.NewReader(`{"email":"alice@example.com"}`))
		r = r.WithContext(context.WithValue(r.Context(), claimsKey, agent))
		rec := httptest.NewRecorder()
		call(rec, r)
		if rec.Code != http.StatusForbidden {
			t.Errorf("%s: status %d, want 403", name, rec.Code)
		}
	}
}

func TestCustomerRejectsBadEmail(t *testing.T) {
	h := &handlers{}
	rec := httptest.NewRecorder()
	h.customerLookup(rec, adminRequest("GET", "/customers?email=nope", nil))
	if rec.Code != http.StatusBadRequest {
		t.Errorf("lookup status %d", rec.Code)
	}
	rec = httptest.NewRecorder()
	h.customerErase(rec, adminRequest("POST", "/customers/erase", map[string]any{"email": "alice@example.com", "mode": "shred"}))
	if rec.Code != http.StatusBadRequest {
		t.Errorf("erase with bad mode: status %d", rec.Code)
	}
}

// Needs a MongoDB: HELPDESK_TEST_MONGO=mongodb://localhost:27017 go test ./internal/api
func TestCustomerDataFlow(t *testing.T) {
	uri := os.Getenv("HELPDESK_TEST_MONGO")
	if uri == "" {
		t.Skip("HELPDESK_TEST_MONGO not set")
	}
	ctx := context.Background()
	db, err := store.Connect(ctx, uri, "helpdesk_test_"+bson.NewObjectID().Hex())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Disconnect(ctx)
	defer db.Attachments().Database().Drop(ctx)
	h := &handlers{db: db}

	const email = "alice@example.com"
	now := time.Now()

	att, err := db.Attachments().InsertOne(ctx, models.Attachment{Filename: "../scan.pdf", ContentType: "application/pdf", Size: 5, Data: []byte("%PDF-"), CreatedAt: now})
	if err != nil {
		t.Fatal(err)
	}
	attID := att.InsertedID.(bson.ObjectID).Hex()
	otherAtt, _ := db.Attachments().InsertOne(ctx, models.Attachment{Filename: "bob.txt", Size: 3, Data: []byte("bob"), CreatedAt: now})
	otherAttID := otherAtt.InsertedID.(bson.ObjectID).Hex()

	insert := func(tk models.Ticket) string {
		res, err := db.Tickets().InsertOne(ctx, tk)
		if err != nil {
			t.Fatal(err)
		}
		return res.InsertedID.(bson.ObjectID).Hex()
	}
	aliceCase := insert(models.Ticket{
		Number: 1000, Subject: "Alice's printer", Status: models.TicketStatusActive, ThreadTopic: "topic", EmailThreadID: "<t@x>",
		Requester: models.Requester{Name: "Alice", Email: "Alice@Example.com"},
		CreatedAt: now, UpdatedAt: now,
		Messages: []models.Message{
			{MessageID: "<1@x>", From: "Alice <alice@example.com>", Body: "My printer is on fire", RawEmail: []byte("From: alice\r\n\r\nfire"), CreatedAt: now,
				Attachments: []models.MessageAttachment{{AttachmentID: attID, Filename: "../scan.pdf", Size: 5}}},
			{From: "agent@acme.test", Body: "Note: Alice is difficult", Private: true, CreatedAt: now},
		},
	})
	bobCase := insert(models.Ticket{
		Number: 1001, Subject: "Bob's problem", Status: models.TicketStatusActive,
		Requester: models.Requester{Name: "Bob", Email: "bob@example.com"},
		CreatedAt: now, UpdatedAt: now,
		Messages: []models.Message{
			{From: "bob@example.com", Cc: []string{"alice@example.com"}, Body: "cc alice", CreatedAt: now,
				Attachments: []models.MessageAttachment{{AttachmentID: otherAttID, Filename: "bob.txt", Size: 3}}},
			{From: "bob@example.com", Body: "private bob stuff", CreatedAt: now},
		},
	})
	insert(models.Ticket{Number: 1002, Subject: "Carol", Requester: models.Requester{Email: "carol@example.com"},
		Messages: []models.Message{{From: "carol@example.com", Body: "hi"}}, CreatedAt: now, UpdatedAt: now})

	// Lookup
	rec := httptest.NewRecorder()
	h.customerLookup(rec, adminRequest("GET", "/customers?email=ALICE@example.com", nil))
	var look struct {
		Requester, Participant customerTotals
		Cases                  []customerCaseSummary
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &look); err != nil || rec.Code != 200 {
		t.Fatalf("lookup %d: %s", rec.Code, rec.Body.String())
	}
	if len(look.Cases) != 2 || look.Requester.Cases != 1 || look.Requester.Messages != 2 || look.Requester.Attachments != 1 ||
		look.Participant.Cases != 1 || look.Participant.Messages != 1 {
		t.Fatalf("lookup = %+v", look)
	}

	// Export, with private notes
	rec = httptest.NewRecorder()
	h.customerExport(rec, adminRequest("GET", "/customers/export?email=alice@example.com", nil))
	files := readZip(t, rec.Body.Bytes())
	if string(files["cases/1000/emails/000.eml"]) != "From: alice\r\n\r\nfire" {
		t.Errorf("missing original email: %v", keys(files))
	}
	if string(files["cases/1000/attachments/m000-a00-scan.pdf"]) != "%PDF-" {
		t.Errorf("missing attachment: %v", keys(files))
	}
	if !strings.Contains(string(files["cases/1000/case.json"]), "Alice is difficult") {
		t.Errorf("private note should be exported by default")
	}
	bobJSON := string(files["cases/1001/case.json"])
	if !strings.Contains(bobJSON, "cc alice") || strings.Contains(bobJSON, "private bob stuff") {
		t.Errorf("participant case should hold only the messages naming the address: %s", bobJSON)
	}
	if _, ok := files["cases/1002/case.json"]; ok {
		t.Errorf("unrelated case exported")
	}
	if !strings.Contains(string(files["index.json"]), `"email": "alice@example.com"`) {
		t.Errorf("index.json: %s", files["index.json"])
	}

	// Export without private notes
	rec = httptest.NewRecorder()
	h.customerExport(rec, adminRequest("GET", "/customers/export?email=alice@example.com&include_private=false", nil))
	if strings.Contains(string(readZip(t, rec.Body.Bytes())["cases/1000/case.json"]), "Alice is difficult") {
		t.Errorf("private note exported although excluded")
	}

	// Dry run changes nothing
	rec = httptest.NewRecorder()
	h.customerErase(rec, adminRequest("POST", "/customers/erase", map[string]any{"email": email, "dry_run": true}))
	var dry customerEraseResult
	json.Unmarshal(rec.Body.Bytes(), &dry)
	if rec.Code != 200 || dry.Cases != 1 || dry.Deleted != 0 || len(dry.NotErased) != 1 || dry.NotErased[0].Number != 1001 {
		t.Fatalf("dry run: %d %s", rec.Code, rec.Body.String())
	}
	if n, _ := db.Tickets().CountDocuments(ctx, bson.M{}); n != 3 {
		t.Fatalf("dry run deleted cases: %d left", n)
	}

	// Anonymize
	rec = httptest.NewRecorder()
	h.customerErase(rec, adminRequest("POST", "/customers/erase", map[string]any{"email": email, "mode": "anonymize"}))
	var anon customerEraseResult
	json.Unmarshal(rec.Body.Bytes(), &anon)
	if rec.Code != 200 || anon.Anonymized != 1 || anon.Failed != 0 {
		t.Fatalf("anonymize: %d %s", rec.Code, rec.Body.String())
	}
	var kept models.Ticket
	oid, _ := bson.ObjectIDFromHex(aliceCase)
	if err := db.Tickets().FindOne(ctx, bson.M{"_id": oid}).Decode(&kept); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(kept)
	for _, leak := range []string{"Alice", "alice", "printer", "fire", "difficult", "topic", "t@x", "1@x"} {
		if strings.Contains(string(raw), leak) {
			t.Errorf("anonymized case still holds %q: %s", leak, raw)
		}
	}
	if kept.Number != 1000 || kept.ErasedAt == nil || kept.Status != models.TicketStatusClosed || len(kept.Messages) != 2 || !kept.Messages[1].Private {
		t.Errorf("anonymized case = %+v", kept)
	}
	if n, _ := db.Attachments().CountDocuments(ctx, bson.M{"_id": att.InsertedID}); n != 0 {
		t.Errorf("attachment file kept")
	}
	if n, _ := db.Attachments().CountDocuments(ctx, bson.M{"_id": otherAtt.InsertedID}); n != 1 {
		t.Errorf("someone else's attachment was deleted")
	}

	// Once anonymized, the address no longer finds the case as requester.
	rec = httptest.NewRecorder()
	h.customerErase(rec, adminRequest("POST", "/customers/erase", map[string]any{"email": email}))
	var again customerEraseResult
	json.Unmarshal(rec.Body.Bytes(), &again)
	if again.Cases != 0 || again.Deleted != 0 {
		t.Errorf("second erase found %+v", again)
	}

	// Delete: add a fresh case and remove it for good
	insert(models.Ticket{Number: 1003, Subject: "again", Requester: models.Requester{Email: email},
		Messages: []models.Message{{From: email, Body: "hello again"}}, CreatedAt: now, UpdatedAt: now})
	rec = httptest.NewRecorder()
	h.customerErase(rec, adminRequest("POST", "/customers/erase", map[string]any{"email": email, "mode": "delete"}))
	var del customerEraseResult
	json.Unmarshal(rec.Body.Bytes(), &del)
	if rec.Code != 200 || del.Deleted != 1 {
		t.Fatalf("delete: %d %s", rec.Code, rec.Body.String())
	}
	if n, _ := db.Tickets().CountDocuments(ctx, bson.M{"number": 1003}); n != 0 {
		t.Errorf("case not deleted")
	}
	if n, _ := db.Tickets().CountDocuments(ctx, bson.M{"_id": mustOID(bobCase)}); n != 1 {
		t.Errorf("participant case was erased")
	}

	// The audit log holds hashes and counts, never the address.
	cur, err := db.AuditLog().Find(ctx, bson.M{})
	if err != nil {
		t.Fatal(err)
	}
	var entries []models.AuditEntry
	if err := cur.All(ctx, &entries); err != nil {
		t.Fatal(err)
	}
	actions := map[string]int{}
	for _, e := range entries {
		actions[e.Action+"/"+e.Mode]++
		if e.SubjectHash != emailHash(email) || e.ActorName != "Admin" {
			t.Errorf("audit entry = %+v", e)
		}
		if b, _ := json.Marshal(e); strings.Contains(string(b), "alice") {
			t.Errorf("audit entry leaks the address: %s", b)
		}
	}
	if actions["customer_export/"] != 2 || actions["customer_erase/anonymize"] != 1 || actions["customer_erase/delete"] != 1 || len(entries) != 4 {
		t.Errorf("audit actions = %v", actions)
	}
}

func mustOID(hex string) bson.ObjectID {
	oid, err := bson.ObjectIDFromHex(hex)
	if err != nil {
		panic(err)
	}
	return oid
}

func readZip(t *testing.T, data []byte) map[string][]byte {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("bad zip: %v", err)
	}
	out := map[string][]byte{}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(rc)
		rc.Close()
		out[f.Name] = b
	}
	return out
}

func keys(m map[string][]byte) []string {
	var k []string
	for name := range m {
		k = append(k, name)
	}
	return k
}

func TestMailMessageIDs(t *testing.T) {
	got := mailMessageIDs([]models.Ticket{
		{Messages: []models.Message{{MessageID: "<a@x>"}, {}, {MessageID: "<b@x>"}}},
		{Messages: []models.Message{{MessageID: "<a@x>"}}},
	})
	if strings.Join(got, ",") != "<a@x>,<b@x>" {
		t.Errorf("ids = %v", got)
	}
}

// Needs a MongoDB, like TestCustomerDataFlow.
func TestCustomerErasePurgesMail(t *testing.T) {
	uri := os.Getenv("HELPDESK_TEST_MONGO")
	if uri == "" {
		t.Skip("HELPDESK_TEST_MONGO not set")
	}
	ctx := context.Background()
	db, err := store.Connect(ctx, uri, "helpdesk_test_"+bson.NewObjectID().Hex())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Disconnect(ctx)
	defer db.Attachments().Database().Drop(ctx)
	h := &handlers{db: db}

	const email = "alice@example.com"
	now := time.Now()
	mailbox := func(name, imapHost string) string {
		res, err := db.Mailboxes().InsertOne(ctx, models.Mailbox{Name: name, Slug: name, Email: models.EmailSettings{IMAPHost: imapHost}})
		if err != nil {
			t.Fatal(err)
		}
		return res.InsertedID.(bson.ObjectID).Hex()
	}
	withIMAP, noIMAP := mailbox("support", "imap.example.com"), mailbox("legacy", "")
	insert := func(number int, mailboxID, requester string, ids ...string) {
		var msgs []models.Message
		for _, id := range ids {
			msgs = append(msgs, models.Message{MessageID: id, From: requester})
		}
		if _, err := db.Tickets().InsertOne(ctx, models.Ticket{Number: number, MailboxID: mailboxID,
			Requester: models.Requester{Email: requester}, Messages: msgs, CreatedAt: now, UpdatedAt: now}); err != nil {
			t.Fatal(err)
		}
	}
	insert(1, withIMAP, email, "<a@x>", "<reply-a@x>")
	insert(2, noIMAP, email, "<b@x>")
	insert(3, withIMAP, "bob@example.com", "<bob@x>")

	orig := purgeMailFunc
	defer func() { purgeMailFunc = orig }()

	erase := func(body map[string]any) (*httptest.ResponseRecorder, customerEraseResult) {
		rec := httptest.NewRecorder()
		h.customerErase(rec, adminRequest("POST", "/customers/erase", body))
		var out customerEraseResult
		json.Unmarshal(rec.Body.Bytes(), &out)
		return rec, out
	}
	cases := func() int64 { n, _ := db.Tickets().CountDocuments(ctx, bson.M{}); return n }

	// A dry run reports how many messages would be looked up, and touches nothing.
	called := 0
	purgeMailFunc = func(context.Context, models.EmailSettings, []string) (int, error) { called++; return 0, nil }
	_, dry := erase(map[string]any{"email": email, "purge_mail": true, "dry_run": true})
	if dry.MailMessages != 3 || called != 0 || cases() != 3 {
		t.Fatalf("dry run = %+v, called %d, cases %d", dry, called, cases())
	}

	// When the mail server refuses, nothing is erased, so it can be retried.
	purgeMailFunc = func(context.Context, models.EmailSettings, []string) (int, error) {
		return 0, errors.New("imap select Sent: no such folder")
	}
	rec, _ := erase(map[string]any{"email": email, "purge_mail": true})
	if rec.Code != http.StatusBadGateway || !strings.Contains(rec.Body.String(), "MAIL_PURGE_FAILED") || !strings.Contains(rec.Body.String(), "support") {
		t.Fatalf("failed purge: %d %s", rec.Code, rec.Body.String())
	}
	if cases() != 3 {
		t.Fatalf("cases were erased although the purge failed: %d left", cases())
	}

	// Success: only the customer's own mail, in the mailbox that has IMAP.
	var gotHost string
	var gotIDs []string
	purgeMailFunc = func(_ context.Context, cfg models.EmailSettings, ids []string) (int, error) {
		gotHost, gotIDs = cfg.IMAPHost, ids
		return len(ids) + 1, nil // a copy in the Sent folder too
	}
	rec, res := erase(map[string]any{"email": email, "purge_mail": true})
	if rec.Code != 200 || res.Deleted != 2 || res.MailPurged != 3 || len(res.MailSkipped) != 1 || res.MailSkipped[0] != "legacy" {
		t.Fatalf("purge: %d %s", rec.Code, rec.Body.String())
	}
	if gotHost != "imap.example.com" || strings.Join(gotIDs, ",") != "<a@x>,<reply-a@x>" {
		t.Errorf("purged %v from %q", gotIDs, gotHost)
	}
	if cases() != 1 {
		t.Errorf("%d cases left, want only Bob's", cases())
	}

	entries, _ := db.AuditLog().CountDocuments(ctx, bson.M{"action": "customer_erase", "mail_purged": 3})
	if entries != 1 {
		t.Errorf("audit entry missing the purge count")
	}
}
