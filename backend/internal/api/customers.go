package api

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	netmail "net/mail"
	"regexp"
	"strings"
	"time"

	"github.com/helpdesk/backend/internal/email"
	"github.com/helpdesk/backend/internal/models"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// Customer-level data protection: find everything held about one email
// address, hand a copy to the person (access, portability), and remove it
// (erasure). All of it is admin only.
//
// A case is linked to a customer in one of two ways:
//   - "requester": the customer started the case. The whole conversation is
//     theirs, so export and erase cover all of it, private notes included.
//   - "participant": the address only appears in the From, To or Cc of some
//     messages of someone else's case. Export covers just those messages. Erase
//     never touches these cases, since they hold another person's data. They are
//     listed so an admin can deal with them by hand.

const (
	roleRequester   = "requester"
	roleParticipant = "participant"

	erasedPlaceholder = "[erased]"

	modeDelete    = "delete"
	modeAnonymize = "anonymize"

	// An export or erasure of a big customer can run for a long time.
	customerOpTimeout = 15 * time.Minute
)

// normalizeCustomerEmail returns the lower-case address from user input such as
// "Alice@Example.com" or "Alice <alice@example.com>".
func normalizeCustomerEmail(raw string) (string, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", false
	}
	addr, err := netmail.ParseAddress(raw)
	if err != nil || !strings.Contains(addr.Address, "@") {
		return "", false
	}
	return strings.ToLower(addr.Address), true
}

// emailHash identifies a customer in the audit log without storing the address.
func emailHash(email string) string {
	sum := sha256.Sum256([]byte(strings.ToLower(strings.TrimSpace(email))))
	return hex.EncodeToString(sum[:])
}

func isAddressChar(b byte) bool {
	return b >= 'a' && b <= 'z' || b >= '0' && b <= '9' || b == '.' || b == '_' || b == '%' || b == '+' || b == '-'
}

// fieldHasAddress reports whether an address header value ("Name <a@b>, c@d" or
// a bare address) contains the given lower-case address.
func fieldHasAddress(field, email string) bool {
	if addrs, err := netmail.ParseAddressList(field); err == nil {
		for _, a := range addrs {
			if strings.EqualFold(a.Address, email) {
				return true
			}
		}
		return false
	}
	// A malformed header: look for the address as a whole token.
	lower := strings.ToLower(field)
	for from := 0; ; {
		i := strings.Index(lower[from:], email)
		if i < 0 {
			return false
		}
		start, end := from+i, from+i+len(email)
		if (start == 0 || !isAddressChar(lower[start-1])) && (end == len(lower) || !isAddressChar(lower[end])) {
			return true
		}
		from = start + 1
	}
}

// messageMentions reports whether the address is the sender or a recipient.
func messageMentions(m models.Message, email string) bool {
	if fieldHasAddress(m.From, email) {
		return true
	}
	for _, f := range m.To {
		if fieldHasAddress(f, email) {
			return true
		}
	}
	for _, f := range m.Cc {
		if fieldHasAddress(f, email) {
			return true
		}
	}
	return false
}

// customerRole tells how a case relates to the address. It returns "" when the
// case has nothing to do with it.
func customerRole(t models.Ticket, email string) string {
	if fieldHasAddress(t.Requester.Email, email) {
		return roleRequester
	}
	for _, m := range t.Messages {
		if messageMentions(m, email) {
			return roleParticipant
		}
	}
	return ""
}

// customerMessageIndexes lists the messages of a case that belong to the
// customer: all of them for a requester, only those naming the address for a
// participant. Private notes are left out unless includePrivate is set.
func customerMessageIndexes(t models.Ticket, role, email string, includePrivate bool) []int {
	var idx []int
	for i, m := range t.Messages {
		if m.Private && !includePrivate {
			continue
		}
		if role == roleRequester || messageMentions(m, email) {
			idx = append(idx, i)
		}
	}
	return idx
}

// customerFilter is a coarse database filter. The exact match is made in Go,
// since a header holds display names and several addresses.
func customerFilter(email string) bson.M {
	re := bson.Regex{Pattern: regexp.QuoteMeta(email), Options: "i"}
	return bson.M{"$or": bson.A{
		bson.M{"requester.email": re},
		bson.M{"messages.from": re},
		bson.M{"messages.to": re},
		bson.M{"messages.cc": re},
	}}
}

// eachCustomerTicket calls fn for every case linked to the address, newest
// first. With slim set, the original emails, HTML and file bytes are not loaded.
func (h *handlers) eachCustomerTicket(ctx context.Context, email string, slim bool, fn func(t models.Ticket, role string) error) error {
	opts := options.Find().SetSort(bson.D{{Key: "created_at", Value: -1}})
	if slim {
		opts.SetProjection(bson.M{
			"messages.raw_email":        0,
			"messages.html":             0,
			"messages.attachments.data": 0,
		})
	}
	cur, err := h.db.Tickets().Find(ctx, customerFilter(email), opts)
	if err != nil {
		return err
	}
	defer cur.Close(ctx)
	for cur.Next(ctx) {
		var t models.Ticket
		if err := cur.Decode(&t); err != nil {
			return err
		}
		role := customerRole(t, email)
		if role == "" {
			continue
		}
		if err := fn(t, role); err != nil {
			return err
		}
	}
	return cur.Err()
}

type customerCaseSummary struct {
	ID           string    `json:"id"`
	Number       int       `json:"number"`
	Subject      string    `json:"subject"`
	MailboxID    string    `json:"mailbox_id,omitempty"`
	Status       string    `json:"status"`
	Role         string    `json:"role"`
	Messages     int       `json:"messages"`
	PrivateNotes int       `json:"private_notes"`
	Attachments  int       `json:"attachments"`
	Erased       bool      `json:"erased,omitempty"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

type customerTotals struct {
	Cases       int `json:"cases"`
	Messages    int `json:"messages"`
	Attachments int `json:"attachments"`
}

func summarizeCase(t models.Ticket, role, email string) customerCaseSummary {
	s := customerCaseSummary{
		ID:        t.ID,
		Number:    t.Number,
		Subject:   t.Subject,
		MailboxID: t.MailboxID,
		Status:    string(t.Status),
		Role:      role,
		Erased:    t.ErasedAt != nil,
		CreatedAt: t.CreatedAt,
		UpdatedAt: t.UpdatedAt,
	}
	for _, i := range customerMessageIndexes(t, role, email, true) {
		m := t.Messages[i]
		s.Messages++
		if m.Private {
			s.PrivateNotes++
		}
		s.Attachments += len(m.Attachments)
	}
	return s
}

// customerAdminEmail reads and checks the common input of the three endpoints.
func customerAdminEmail(w http.ResponseWriter, r *http.Request, raw string) (string, bool) {
	if !requireAdmin(r) {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "admin role required")
		return "", false
	}
	email, ok := normalizeCustomerEmail(raw)
	if !ok {
		writeError(w, http.StatusBadRequest, "INVALID_EMAIL", "a valid email address is required")
		return "", false
	}
	return email, true
}

// recordAudit keeps a content-free trace of an export or an erasure.
func (h *handlers) recordAudit(ctx context.Context, entry models.AuditEntry) {
	entry.At = time.Now()
	if claims, ok := ctx.Value(claimsKey).(*jwtClaims); ok && claims != nil {
		entry.ActorID, entry.ActorName = claims.Sub, claims.Name
	}
	if _, err := h.db.AuditLog().InsertOne(ctx, entry); err != nil {
		slog.Error("failed to write audit log", "action", entry.Action, "error", err)
	}
	slog.Info("customer data operation", "action", entry.Action, "mode", entry.Mode, "actor", entry.ActorName,
		"subject_hash", entry.SubjectHash, "cases", entry.Cases, "messages", entry.Messages, "attachments", entry.Attachments)
}

// customerLookup lists the cases held about an email address.
//
//	GET /customers?email=alice@example.com
func (h *handlers) customerLookup(w http.ResponseWriter, r *http.Request) {
	email, ok := customerAdminEmail(w, r, r.URL.Query().Get("email"))
	if !ok {
		return
	}

	cases := []customerCaseSummary{}
	var requester, participant customerTotals
	err := h.eachCustomerTicket(r.Context(), email, true, func(t models.Ticket, role string) error {
		s := summarizeCase(t, role, email)
		cases = append(cases, s)
		totals := &requester
		if role == roleParticipant {
			totals = &participant
		}
		totals.Cases++
		totals.Messages += s.Messages
		totals.Attachments += s.Attachments
		return nil
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"email":       email,
		"requester":   requester,
		"participant": participant,
		"cases":       cases,
	})
}

// ---- Export ----

type exportedMessage struct {
	Index     int      `json:"index"`
	EmailFile string   `json:"email_file,omitempty"`
	Files     []string `json:"files,omitempty"`
	models.Message
}

type exportedCase struct {
	Role string `json:"role"`
	models.Ticket
	// Overrides the embedded ticket's messages, which would give no way to
	// tell which file holds the original email or an attachment.
	Messages []exportedMessage `json:"messages"`
}

type exportIndexEntry struct {
	Folder   string `json:"folder"`
	ID       string `json:"id"`
	Number   int    `json:"number"`
	Subject  string `json:"subject"`
	Role     string `json:"role"`
	Messages int    `json:"messages"`
}

// attachmentBytes returns the content and the metadata of a stored attachment.
func (h *handlers) attachmentBytes(ctx context.Context, ticketID string, att models.MessageAttachment) ([]byte, string, bool) {
	if len(att.Data) > 0 {
		return att.Data, att.Filename, true
	}
	stored, err := h.findTicketAttachment(ctx, ticketID, att.AttachmentID)
	if err != nil || len(stored.Data) == 0 {
		return nil, "", false
	}
	name := att.Filename
	if name == "" {
		name = stored.Filename
	}
	return stored.Data, name, true
}

func zipWrite(zw *zip.Writer, name string, data []byte) error {
	f, err := zw.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: time.Now()})
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	return err
}

// writeCustomerCase adds one case to the archive: its JSON, the original
// emails and the attachment files.
func (h *handlers) writeCustomerCase(ctx context.Context, zw *zip.Writer, folder string, t models.Ticket, role, email string, includePrivate bool) (int, error) {
	indexes := customerMessageIndexes(t, role, email, includePrivate)
	out := exportedCase{Role: role, Ticket: t}
	out.Ticket.Messages = nil
	out.Messages = make([]exportedMessage, 0, len(indexes))

	for _, i := range indexes {
		m := t.Messages[i]
		em := exportedMessage{Index: i, Message: m}
		if len(m.RawEmail) > 0 {
			em.EmailFile = fmt.Sprintf("emails/%03d.eml", i)
			if err := zipWrite(zw, folder+em.EmailFile, m.RawEmail); err != nil {
				return 0, err
			}
		}
		for j, att := range m.Attachments {
			data, name, ok := h.attachmentBytes(ctx, t.ID, att)
			if !ok {
				continue
			}
			file := fmt.Sprintf("attachments/m%03d-a%02d-%s", i, j, sanitizeAttachmentFilename(name))
			if err := zipWrite(zw, folder+file, data); err != nil {
				return 0, err
			}
			em.Files = append(em.Files, file)
		}
		out.Messages = append(out.Messages, em)
	}

	body, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return 0, err
	}
	return len(indexes), zipWrite(zw, folder+"case.json", body)
}

// customerExport sends a ZIP with everything held about an email address.
//
//	GET /customers/export?email=alice@example.com&include_private=true
func (h *handlers) customerExport(w http.ResponseWriter, r *http.Request) {
	email, ok := customerAdminEmail(w, r, r.URL.Query().Get("email"))
	if !ok {
		return
	}
	includePrivate := r.URL.Query().Get("include_private") != "false"

	// The server write timeout would cut a large archive short.
	rc := http.NewResponseController(w)
	_ = rc.SetWriteDeadline(time.Time{})

	ctx, cancel := context.WithTimeout(r.Context(), customerOpTimeout)
	defer cancel()

	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", "customer-export-"+time.Now().Format("2006-01-02")+".zip"))
	w.Header().Set("Cache-Control", "no-store")
	zw := zip.NewWriter(w)

	var index []exportIndexEntry
	audit := models.AuditEntry{Action: "customer_export", SubjectHash: emailHash(email)}
	err := h.eachCustomerTicket(ctx, email, false, func(t models.Ticket, role string) error {
		folder := fmt.Sprintf("cases/%d/", t.Number)
		n, err := h.writeCustomerCase(ctx, zw, folder, t, role, email, includePrivate)
		if err != nil {
			return err
		}
		index = append(index, exportIndexEntry{Folder: folder, ID: t.ID, Number: t.Number, Subject: t.Subject, Role: role, Messages: n})
		audit.Cases++
		audit.Messages += n
		for _, i := range customerMessageIndexes(t, role, email, includePrivate) {
			audit.Attachments += len(t.Messages[i].Attachments)
		}
		return nil
	})
	if err != nil {
		// The status line is gone. Say so inside the archive instead of leaving
		// a file that looks complete.
		slog.Error("customer export failed", "error", err)
		_ = zipWrite(zw, "EXPORT-FAILED.txt", []byte("The export did not finish: "+err.Error()+"\nThis archive is incomplete. Run the export again.\n"))
	}

	if index == nil {
		index = []exportIndexEntry{}
	}
	summary, _ := json.MarshalIndent(map[string]any{
		"email":           email,
		"exported_at":     time.Now().UTC(),
		"include_private": includePrivate,
		"cases":           index,
	}, "", "  ")
	_ = zipWrite(zw, "index.json", summary)
	if err := zw.Close(); err != nil {
		slog.Error("customer export: closing archive", "error", err)
	}
	if err == nil {
		h.recordAudit(context.WithoutCancel(r.Context()), audit)
	}
}

// ---- Erase ----

type erasedCaseRef struct {
	ID      string `json:"id"`
	Number  int    `json:"number"`
	Subject string `json:"subject"`
}

// purgeMailFunc deletes mail from a mail server. Tests replace it.
var purgeMailFunc = email.PurgeMessages

// mailMessageIDs lists the Message-IDs of the given cases, once each.
func mailMessageIDs(tickets []models.Ticket) []string {
	var ids []string
	seen := map[string]bool{}
	for _, t := range tickets {
		for _, m := range t.Messages {
			if m.MessageID != "" && !seen[m.MessageID] {
				seen[m.MessageID] = true
				ids = append(ids, m.MessageID)
			}
		}
	}
	return ids
}

// purgeCustomerMail permanently deletes the mail of the given cases from the
// IMAP inbox, Deleted and Sent folders of their mailboxes. It returns how many
// messages were removed and the names of the mailboxes that could not be
// reached because they have no IMAP settings (or no longer exist).
//
// Any failure aborts: the caller must not erase the cases first, because their
// Message-IDs are the only way to find the mail again.
func (h *handlers) purgeCustomerMail(ctx context.Context, tickets []models.Ticket) (int, []string, error) {
	byMailbox := map[string][]models.Ticket{}
	for _, t := range tickets {
		byMailbox[t.MailboxID] = append(byMailbox[t.MailboxID], t)
	}

	purged := 0
	skipped := []string{}
	for mailboxID, group := range byMailbox {
		ids := mailMessageIDs(group)
		if len(ids) == 0 {
			continue
		}
		var mb models.Mailbox
		oid, err := bson.ObjectIDFromHex(mailboxID)
		if err == nil {
			err = h.db.Mailboxes().FindOne(ctx, bson.M{"_id": oid}).Decode(&mb)
		}
		if err != nil {
			skipped = append(skipped, "(unknown mailbox)")
			continue
		}
		if mb.Email.IMAPHost == "" {
			skipped = append(skipped, mb.Name)
			continue
		}
		n, err := purgeMailFunc(ctx, mb.Email, ids)
		if err != nil {
			return purged, skipped, fmt.Errorf("mailbox %q: %w", mb.Name, err)
		}
		purged += n
	}
	return purged, skipped, nil
}

type customerEraseResult struct {
	Email        string          `json:"email"`
	Mode         string          `json:"mode"`
	DryRun       bool            `json:"dry_run"`
	Cases        int             `json:"cases"`
	Messages     int             `json:"messages"`
	Attachments  int             `json:"attachments"`
	Deleted      int             `json:"deleted"`
	Anonymized   int             `json:"anonymized"`
	Failed       int             `json:"failed"`
	PurgeMail    bool            `json:"purge_mail"`
	MailMessages int             `json:"mail_messages"`
	MailPurged   int             `json:"mail_purged"`
	MailSkipped  []string        `json:"mail_skipped"`
	NotErased    []erasedCaseRef `json:"not_erased"`
	Note         string          `json:"note,omitempty"`
}

// anonymizeCase empties a case but keeps its number, mailbox, status, priority
// and dates, so it still counts in statistics. The subject, the identity, every
// message body and original email, the attachments and the identifiers that tie
// the case to the mailbox are removed.
func (h *handlers) anonymizeCase(ctx context.Context, t models.Ticket, now time.Time) error {
	oid, err := bson.ObjectIDFromHex(t.ID)
	if err != nil {
		return err
	}
	messages := make([]models.Message, len(t.Messages))
	for i, m := range t.Messages {
		messages[i] = models.Message{From: erasedPlaceholder, Private: m.Private, CreatedAt: m.CreatedAt}
	}
	set := bson.M{
		"subject":   erasedPlaceholder,
		"requester": models.Requester{Email: fmt.Sprintf("erased-%d@erased.invalid", t.Number)},
		"messages":  messages,
		"status":    models.TicketStatusClosed,
		"unread":    false,
		"erased_at": now,
	}
	if t.Status != models.TicketStatusClosed || t.ClosedAt == nil {
		set["closed_at"] = now
	}
	_, err = h.db.Tickets().UpdateByID(ctx, oid, bson.M{
		"$set": set,
		"$unset": bson.M{
			"email_thread_id": "",
			"thread_topic":    "",
			"thread_index":    "",
			"hupload_share":   "",
			"hupload_url":     "",
			"parked_until":    "",
			"parked_days":     "",
		},
	})
	return err
}

// customerErase removes a customer's cases. Only cases the customer started are
// erased; cases where they merely appear are reported, not touched.
//
// With purge_mail, the emails are also permanently deleted from the mail
// server before anything is erased here. If that fails, nothing is erased and
// the call can be repeated.
//
//	POST /customers/erase  {"email": "...", "mode": "delete"|"anonymize", "purge_mail": false, "dry_run": false}
func (h *handlers) customerErase(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email     string `json:"email"`
		Mode      string `json:"mode"`
		PurgeMail bool   `json:"purge_mail"`
		DryRun    bool   `json:"dry_run"`
	}
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_JSON", err.Error())
		return
	}
	email, ok := customerAdminEmail(w, r, req.Email)
	if !ok {
		return
	}
	if req.Mode == "" {
		req.Mode = modeDelete
	}
	if req.Mode != modeDelete && req.Mode != modeAnonymize {
		writeError(w, http.StatusBadRequest, "INVALID_MODE", `mode must be "delete" or "anonymize"`)
		return
	}

	_ = http.NewResponseController(w).SetWriteDeadline(time.Time{})

	// Once started, finish even if the browser goes away: a half-done erasure
	// is worse than a finished one.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), customerOpTimeout)
	defer cancel()

	result := customerEraseResult{Email: email, Mode: req.Mode, DryRun: req.DryRun, PurgeMail: req.PurgeMail, MailSkipped: []string{}, NotErased: []erasedCaseRef{}}
	var targets []models.Ticket
	err := h.eachCustomerTicket(ctx, email, true, func(t models.Ticket, role string) error {
		if role != roleRequester {
			result.NotErased = append(result.NotErased, erasedCaseRef{ID: t.ID, Number: t.Number, Subject: t.Subject})
			return nil
		}
		s := summarizeCase(t, role, email)
		result.Cases++
		result.Messages += s.Messages
		result.Attachments += s.Attachments
		targets = append(targets, t)
		return nil
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}
	if len(result.NotErased) > 0 {
		result.Note = "Some cases only mention this address and were left alone. Review them by hand."
	}
	result.MailMessages = len(mailMessageIDs(targets))
	if req.DryRun || len(targets) == 0 {
		writeJSON(w, http.StatusOK, result)
		return
	}

	// First, so that a failure leaves everything as it was.
	if req.PurgeMail {
		purged, skipped, err := h.purgeCustomerMail(ctx, targets)
		if err != nil {
			slog.Error("customer erase: mail purge failed", "error", err)
			writeError(w, http.StatusBadGateway, "MAIL_PURGE_FAILED",
				"nothing was erased, because the emails could not be deleted from the mail server: "+err.Error())
			return
		}
		result.MailPurged, result.MailSkipped = purged, skipped
	}

	now := time.Now()
	var done []models.Ticket
	switch req.Mode {
	case modeDelete:
		oids := make([]bson.ObjectID, 0, len(targets))
		for _, t := range targets {
			if oid, err := bson.ObjectIDFromHex(t.ID); err == nil {
				oids = append(oids, oid)
			}
		}
		res, err := h.db.Tickets().DeleteMany(ctx, bson.M{"_id": bson.M{"$in": oids}})
		if err != nil {
			writeError(w, http.StatusInternalServerError, "DB_ERROR", err.Error())
			return
		}
		result.Deleted = int(res.DeletedCount)
		done = targets
	case modeAnonymize:
		for _, t := range targets {
			if err := h.anonymizeCase(ctx, t, now); err != nil {
				slog.Error("anonymize case failed", "ticket", t.Number, "error", err)
				result.Failed++
				continue
			}
			result.Anonymized++
			done = append(done, t)
		}
	}

	h.deleteTicketAttachments(ctx, done)
	if !req.PurgeMail {
		// Purged mail is already gone. Otherwise keep the old behavior.
		go moveTicketEmails(h.db, done)
	}

	h.recordAudit(ctx, models.AuditEntry{
		Action:       "customer_erase",
		Mode:         req.Mode,
		SubjectHash:  emailHash(email),
		Cases:        result.Cases,
		Messages:     result.Messages,
		Attachments:  result.Attachments,
		MailPurged:   result.MailPurged,
		SkippedCases: len(result.NotErased),
		Failed:       result.Failed,
	})
	writeJSON(w, http.StatusOK, result)
}
