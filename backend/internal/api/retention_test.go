package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/helpdesk/backend/internal/models"
	"github.com/helpdesk/backend/internal/store"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func openRetentionTestDB(t *testing.T) *store.DB {
	t.Helper()
	uri := os.Getenv("HELPDESK_TEST_MONGO")
	if uri == "" {
		t.Skip("HELPDESK_TEST_MONGO not set")
	}
	ctx := context.Background()
	db, err := store.Connect(ctx, uri, "helpdesk_test_"+bson.NewObjectID().Hex())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = db.Tickets().Database().Drop(context.Background())
		db.Disconnect(context.Background())
	})
	return db
}

func TestRetentionSettingsValidation(t *testing.T) {
	h := &handlers{}

	// Non-admin is forbidden.
	agentReq := httptest.NewRequest(http.MethodPut, "/api/v1/settings/retention", nil)
	agentReq = agentReq.WithContext(context.WithValue(agentReq.Context(), claimsKey, &jwtClaims{Sub: "a1", Role: string(models.RoleAgent)}))
	rec := httptest.NewRecorder()
	h.updateRetentionSettings(rec, agentReq)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("non-admin status = %d, want 403", rec.Code)
	}

	// Enabling with days < 1 is rejected.
	rec = httptest.NewRecorder()
	h.updateRetentionSettings(rec, adminRequest(http.MethodPut, "/api/v1/settings/retention", map[string]any{
		"enabled": true,
		"days":    0,
	}))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("enabled with 0 days status = %d, want 400", rec.Code)
	}
}

func TestRetentionSettingsAPI(t *testing.T) {
	db := openRetentionTestDB(t)
	h := &handlers{db: db}

	// Valid enable succeeds and is returned by getSettings.
	rec := httptest.NewRecorder()
	h.updateRetentionSettings(rec, adminRequest(http.MethodPut, "/api/v1/settings/retention", map[string]any{
		"enabled": true,
		"days":    30,
	}))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("enable retention status = %d, want 204 (%s)", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	h.getSettings(rec, adminRequest(http.MethodGet, "/api/v1/settings", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("getSettings status = %d, want 200", rec.Code)
	}
	var got struct {
		Retention models.RetentionSettings `json:"retention"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("unmarshal getSettings: %v", err)
	}
	if !got.Retention.Enabled || got.Retention.Days != 30 {
		t.Fatalf("retention = %+v, want enabled=true days=30", got.Retention)
	}
}

func TestRunRetentionDisabledKeepsClosedCases(t *testing.T) {
	db := openRetentionTestDB(t)
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Second)
	old := now.Add(-100 * 24 * time.Hour)

	if _, err := db.Tickets().InsertOne(ctx, models.Ticket{
		Number:    1001,
		Subject:   "Old closed case",
		Status:    models.TicketStatusClosed,
		CreatedAt: old,
		UpdatedAt: old,
		ClosedAt:  &old,
	}); err != nil {
		t.Fatalf("insert ticket: %v", err)
	}

	origPurge := purgeMailFunc
	called := false
	purgeMailFunc = func(ctx context.Context, cfg models.EmailSettings, ids []string) (int, error) {
		called = true
		return 0, nil
	}
	t.Cleanup(func() { purgeMailFunc = origPurge })

	res, err := RunRetention(ctx, db, now)
	if err != nil {
		t.Fatalf("RunRetention: %v", err)
	}
	if res.Enabled || res.Deleted != 0 || called {
		t.Fatalf("disabled retention should do nothing: res=%+v called=%v", res, called)
	}
	n, _ := db.Tickets().CountDocuments(ctx, bson.M{})
	if n != 1 {
		t.Fatalf("tickets remaining = %d, want 1", n)
	}
}

func TestRunRetentionDeletesExpiredAndPurgesMail(t *testing.T) {
	db := openRetentionTestDB(t)
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Second)

	// Enable 30-day retention.
	if _, err := db.Settings().InsertOne(ctx, models.Settings{
		ID:        "global",
		Retention: models.RetentionSettings{Enabled: true, Days: 30},
	}); err != nil {
		t.Fatalf("insert settings: %v", err)
	}

	// Create two mailboxes: one succeeds, one fails IMAP purge.
	mbOKRes, err := db.Mailboxes().InsertOne(ctx, models.Mailbox{
		Name:    "Support",
		Slug:    "support",
		Enabled: true,
		Email:   models.EmailSettings{IMAPHost: "imap.ok.test"},
	})
	if err != nil {
		t.Fatalf("insert ok mailbox: %v", err)
	}
	mbOKID := mbOKRes.InsertedID.(bson.ObjectID).Hex()

	mbFailRes, err := db.Mailboxes().InsertOne(ctx, models.Mailbox{
		Name:    "Broken",
		Slug:    "broken",
		Enabled: true,
		Email:   models.EmailSettings{IMAPHost: "imap.fail.test"},
	})
	if err != nil {
		t.Fatalf("insert fail mailbox: %v", err)
	}
	mbFailID := mbFailRes.InsertedID.(bson.ObjectID).Hex()

	expiredTime := now.Add(-31 * 24 * time.Hour)
	recentTime := now.Add(-10 * 24 * time.Hour)

	attID := bson.NewObjectID()
	expOKRes, err := db.Tickets().InsertOne(ctx, models.Ticket{
		Number:    2001,
		MailboxID: mbOKID,
		Subject:   "Expired closed",
		Status:    models.TicketStatusClosed,
		CreatedAt: expiredTime,
		UpdatedAt: expiredTime,
		ClosedAt:  &expiredTime,
		Messages: []models.Message{
			{
				MessageID: "<m1@ok.test>",
				From:      "alice@example.com",
				Attachments: []models.MessageAttachment{
					{AttachmentID: attID.Hex(), Filename: "doc.pdf"},
				},
			},
			{MessageID: "<m2@ok.test>", From: "support@example.com"},
		},
	})
	if err != nil {
		t.Fatalf("insert expired ok ticket: %v", err)
	}
	expOKID := expOKRes.InsertedID.(bson.ObjectID).Hex()

	if _, err := db.Attachments().InsertOne(ctx, bson.M{
		"_id":       attID,
		"ticket_id": expOKID,
		"filename":  "doc.pdf",
	}); err != nil {
		t.Fatalf("insert attachment: %v", err)
	}

	// Recently closed ticket: must be kept.
	if _, err := db.Tickets().InsertOne(ctx, models.Ticket{
		Number:    2002,
		MailboxID: mbOKID,
		Subject:   "Recent closed",
		Status:    models.TicketStatusClosed,
		CreatedAt: recentTime,
		UpdatedAt: recentTime,
		ClosedAt:  &recentTime,
		Messages:  []models.Message{{MessageID: "<recent@ok.test>"}},
	}); err != nil {
		t.Fatalf("insert recent ticket: %v", err)
	}

	// Old but non-closed ticket: must be kept.
	if _, err := db.Tickets().InsertOne(ctx, models.Ticket{
		Number:    2003,
		MailboxID: mbOKID,
		Subject:   "Old active",
		Status:    models.TicketStatusActive,
		CreatedAt: expiredTime,
		UpdatedAt: expiredTime,
		Messages:  []models.Message{{MessageID: "<active@ok.test>"}},
	}); err != nil {
		t.Fatalf("insert active ticket: %v", err)
	}

	// Expired closed ticket in failing mailbox: must be kept when IMAP purge fails.
	if _, err := db.Tickets().InsertOne(ctx, models.Ticket{
		Number:    2004,
		MailboxID: mbFailID,
		Subject:   "Expired but IMAP fails",
		Status:    models.TicketStatusClosed,
		CreatedAt: expiredTime,
		UpdatedAt: expiredTime,
		ClosedAt:  &expiredTime,
		Messages:  []models.Message{{MessageID: "<m1@fail.test>"}},
	}); err != nil {
		t.Fatalf("insert fail ticket: %v", err)
	}

	origPurge := purgeMailFunc
	var purgedIDs []string
	purgeMailFunc = func(ctx context.Context, cfg models.EmailSettings, ids []string) (int, error) {
		if cfg.IMAPHost == "imap.fail.test" {
			return 0, errors.New("imap unreachable")
		}
		purgedIDs = append(purgedIDs, ids...)
		return len(ids), nil
	}
	t.Cleanup(func() { purgeMailFunc = origPurge })

	res, err := RunRetention(ctx, db, now)
	if err != nil {
		t.Fatalf("RunRetention: %v", err)
	}
	if res.Matched != 2 || res.Deleted != 1 || res.MailPurged != 2 || res.Failed != 1 {
		t.Fatalf("unexpected retention result: %+v", res)
	}
	if len(purgedIDs) != 2 {
		t.Fatalf("purgedIDs = %v, want 2 IDs", purgedIDs)
	}

	// Attachment of deleted ticket should be gone.
	attCount, _ := db.Attachments().CountDocuments(ctx, bson.M{"_id": attID})
	if attCount != 0 {
		t.Fatalf("attachment count = %d, want 0", attCount)
	}

	// Remaining tickets: 2002 (recent closed), 2003 (active), 2004 (IMAP failed).
	remaining, _ := db.Tickets().CountDocuments(ctx, bson.M{})
	if remaining != 3 {
		t.Fatalf("remaining tickets = %d, want 3", remaining)
	}
}

func TestClosedAtResetsOnReopenAndRestartsOnClose(t *testing.T) {
	db := openRetentionTestDB(t)
	h := &handlers{db: db}
	ctx := context.Background()

	old := time.Now().UTC().Add(-60 * 24 * time.Hour).Truncate(time.Second)
	ins, err := db.Tickets().InsertOne(ctx, models.Ticket{
		Number:    3001,
		Subject:   "Lifecycle case",
		Status:    models.TicketStatusActive,
		CreatedAt: old,
		UpdatedAt: old,
	})
	if err != nil {
		t.Fatalf("insert ticket: %v", err)
	}
	oid := ins.InsertedID.(bson.ObjectID)
	idHex := oid.Hex()

	loadTicket := func() models.Ticket {
		var tk models.Ticket
		if err := db.Tickets().FindOne(ctx, bson.M{"_id": oid}).Decode(&tk); err != nil {
			t.Fatalf("load ticket: %v", err)
		}
		return tk
	}

	// 1. Close via changeTicketStatus -> sets closed_at.
	req := adminRequest(http.MethodPut, "/api/v1/tickets/"+idHex+"/status", map[string]string{"status": "closed"})
	req.SetPathValue("id", idHex)
	rec := httptest.NewRecorder()
	h.changeTicketStatus(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("close status = %d, want 204", rec.Code)
	}
	tk := loadTicket()
	if tk.Status != models.TicketStatusClosed || tk.ClosedAt == nil {
		t.Fatalf("after close: status=%q closed_at=%v", tk.Status, tk.ClosedAt)
	}

	// Backdate closed_at to simulate time passing.
	if _, err := db.Tickets().UpdateByID(ctx, oid, bson.M{"$set": bson.M{"closed_at": old}}); err != nil {
		t.Fatalf("backdate closed_at: %v", err)
	}

	// 2. Reopen via changeTicketStatus -> unsets closed_at.
	req = adminRequest(http.MethodPut, "/api/v1/tickets/"+idHex+"/status", map[string]string{"status": "active"})
	req.SetPathValue("id", idHex)
	rec = httptest.NewRecorder()
	h.changeTicketStatus(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("reopen status = %d, want 204", rec.Code)
	}
	tk = loadTicket()
	if tk.Status != models.TicketStatusActive || tk.ClosedAt != nil {
		t.Fatalf("after reopen: status=%q closed_at=%v, want active & nil", tk.Status, tk.ClosedAt)
	}

	// 3. Close again via updateTicket -> sets fresh closed_at (timer restarted).
	req = adminRequest(http.MethodPut, "/api/v1/tickets/"+idHex, map[string]string{"status": "closed"})
	req.SetPathValue("id", idHex)
	rec = httptest.NewRecorder()
	h.updateTicket(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("re-close status = %d, want 204", rec.Code)
	}
	tk = loadTicket()
	if tk.Status != models.TicketStatusClosed || tk.ClosedAt == nil || !tk.ClosedAt.After(old) {
		t.Fatalf("after re-close: status=%q closed_at=%v, want closed & fresh timestamp", tk.Status, tk.ClosedAt)
	}

	// 4. Bulk set_status to parked -> unsets closed_at.
	req = adminRequest(http.MethodPost, "/api/v1/tickets/bulk", map[string]any{
		"ids":       []string{idHex},
		"action":    "set_status",
		"status":    "parked",
		"park_days": 7,
	})
	rec = httptest.NewRecorder()
	h.bulkTicketAction(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("bulk reopen status = %d, want 200", rec.Code)
	}
	tk = loadTicket()
	if tk.Status != models.TicketStatusParked || tk.ClosedAt != nil {
		t.Fatalf("after bulk parked: status=%q closed_at=%v, want parked & nil", tk.Status, tk.ClosedAt)
	}

	// 5. Bulk set_status to closed -> sets closed_at.
	req = adminRequest(http.MethodPost, "/api/v1/tickets/bulk", map[string]any{
		"ids":    []string{idHex},
		"action": "set_status",
		"status": "closed",
	})
	rec = httptest.NewRecorder()
	h.bulkTicketAction(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("bulk close status = %d, want 200", rec.Code)
	}
	tk = loadTicket()
	if tk.Status != models.TicketStatusClosed || tk.ClosedAt == nil {
		t.Fatalf("after bulk close: status=%q closed_at=%v, want closed & non-nil", tk.Status, tk.ClosedAt)
	}
}
