package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"mime/multipart"
	"net/http"
	"path"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/helpdesk/backend/internal/email"
	"github.com/helpdesk/backend/internal/models"
	"go.mongodb.org/mongo-driver/v2/bson"
)

// Limits for files attached to a reply. The total stays below the 25 MB that
// many SMTP servers accept once base64 encoding has added a third.
const (
	maxReplyAttachments        = 10
	maxReplyAttachmentSize     = 10 << 20
	maxReplyAttachmentsTotal   = 20 << 20
	maxReplyMultipartOverhead  = 1 << 20
	maxReplyFilenameBytes      = 150
	replyMultipartMemoryBudget = 8 << 20
)

type replyUpload struct {
	Filename    string
	ContentType string
	Data        []byte
}

type replyRequestError struct {
	Status  int
	Code    string
	Message string
}

func (e *replyRequestError) Error() string { return e.Message }

// readReplyRequest reads a reply sent either as plain JSON, or as
// multipart/form-data with the message as JSON in the "message" field and the
// attachments in repeated "files" fields.
func readReplyRequest(w http.ResponseWriter, r *http.Request) (models.Message, []replyUpload, *replyRequestError) {
	var msg models.Message

	mediaType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if mediaType != "multipart/form-data" {
		if err := readJSON(r, &msg); err != nil {
			return msg, nil, &replyRequestError{http.StatusBadRequest, "INVALID_JSON", err.Error()}
		}
		// Attachments only ever come from uploads, never from the request's JSON.
		msg.Attachments = nil
		return msg, nil, nil
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxReplyAttachmentsTotal+maxReplyMultipartOverhead)
	if err := r.ParseMultipartForm(replyMultipartMemoryBudget); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			return msg, nil, &replyRequestError{http.StatusRequestEntityTooLarge, "ATTACHMENTS_TOO_LARGE",
				fmt.Sprintf("attachments are limited to %d MB in total", maxReplyAttachmentsTotal>>20)}
		}
		return msg, nil, &replyRequestError{http.StatusBadRequest, "INVALID_MULTIPART", err.Error()}
	}
	form := r.MultipartForm
	defer form.RemoveAll()

	raw := ""
	if vals := form.Value["message"]; len(vals) > 0 {
		raw = vals[0]
	}
	if err := json.Unmarshal([]byte(raw), &msg); err != nil {
		return msg, nil, &replyRequestError{http.StatusBadRequest, "INVALID_JSON", "invalid message field: " + err.Error()}
	}
	msg.Attachments = nil

	headers := form.File["files"]
	if len(headers) > maxReplyAttachments {
		return msg, nil, &replyRequestError{http.StatusBadRequest, "TOO_MANY_ATTACHMENTS",
			fmt.Sprintf("at most %d files can be attached", maxReplyAttachments)}
	}

	var uploads []replyUpload
	total := 0
	for _, fh := range headers {
		if fh.Size > maxReplyAttachmentSize {
			return msg, nil, &replyRequestError{http.StatusRequestEntityTooLarge, "ATTACHMENT_TOO_LARGE",
				fmt.Sprintf("%q is larger than %d MB", fh.Filename, maxReplyAttachmentSize>>20)}
		}
		total += int(fh.Size)
		if total > maxReplyAttachmentsTotal {
			return msg, nil, &replyRequestError{http.StatusRequestEntityTooLarge, "ATTACHMENTS_TOO_LARGE",
				fmt.Sprintf("attachments are limited to %d MB in total", maxReplyAttachmentsTotal>>20)}
		}
		data, err := readMultipartFile(fh)
		if err != nil {
			return msg, nil, &replyRequestError{http.StatusBadRequest, "INVALID_ATTACHMENT", err.Error()}
		}
		if len(data) == 0 {
			continue // an empty file is not worth sending
		}
		uploads = append(uploads, replyUpload{
			Filename:    sanitizeAttachmentFilename(fh.Filename),
			ContentType: resolveAttachmentContentType(fh.Header.Get("Content-Type"), data),
			Data:        data,
		})
	}
	return msg, uploads, nil
}

func readMultipartFile(fh *multipart.FileHeader) ([]byte, error) {
	f, err := fh.Open()
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, maxReplyAttachmentSize+1))
}

// sanitizeAttachmentFilename strips any directory part and control characters
// and keeps the name short enough for a MIME header, preserving its extension.
func sanitizeAttachmentFilename(name string) string {
	name = strings.ReplaceAll(name, "\\", "/")
	name = path.Base(name)
	name = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f || r == utf8.RuneError {
			return -1
		}
		return r
	}, name)
	name = strings.TrimSpace(name)
	if name == "" || name == "." || name == "/" {
		return "attachment"
	}
	if len(name) > maxReplyFilenameBytes {
		ext := path.Ext(name)
		if len(ext) > 20 {
			ext = ""
		}
		stem := name[:len(name)-len(ext)]
		limit := maxReplyFilenameBytes - len(ext)
		for limit > 0 && !utf8.RuneStart(stem[limit]) {
			limit--
		}
		name = stem[:limit] + ext
	}
	return name
}

// resolveAttachmentContentType trusts a well-formed declared type, and falls
// back to sniffing the content when the browser gave none.
func resolveAttachmentContentType(declared string, data []byte) string {
	if mediaType, params, err := mime.ParseMediaType(declared); err == nil && strings.Contains(mediaType, "/") && mediaType != "application/octet-stream" {
		if formatted := mime.FormatMediaType(mediaType, params); formatted != "" {
			return formatted
		}
	}
	sniffed := data
	if len(sniffed) > 512 {
		sniffed = sniffed[:512]
	}
	return http.DetectContentType(sniffed)
}

// storeReplyUploads saves the uploaded files in the attachments collection and
// returns the references to store on the message. On failure nothing is kept.
func (h *handlers) storeReplyUploads(ctx context.Context, ticketID string, uploads []replyUpload) ([]models.MessageAttachment, error) {
	var refs []models.MessageAttachment
	var inserted []bson.ObjectID
	for _, up := range uploads {
		res, err := h.db.Attachments().InsertOne(ctx, models.Attachment{
			TicketID:    ticketID,
			Filename:    up.Filename,
			ContentType: up.ContentType,
			Size:        int64(len(up.Data)),
			Data:        up.Data,
			CreatedAt:   time.Now(),
		})
		if err != nil {
			h.deleteAttachmentDocs(ctx, inserted)
			return nil, err
		}
		oid, _ := res.InsertedID.(bson.ObjectID)
		inserted = append(inserted, oid)
		refs = append(refs, models.MessageAttachment{
			AttachmentID: oid.Hex(),
			Filename:     up.Filename,
			ContentType:  up.ContentType,
			Size:         len(up.Data),
		})
	}
	return refs, nil
}

func (h *handlers) deleteAttachmentDocs(ctx context.Context, ids []bson.ObjectID) {
	if len(ids) == 0 {
		return
	}
	if _, err := h.db.Attachments().DeleteMany(ctx, bson.M{"_id": bson.M{"$in": ids}}); err != nil {
		slog.Warn("failed to clean up attachment docs", "error", err)
	}
}

// ticketAttachmentFilter matches every document in the attachments collection
// that belongs to the given tickets: those stamped with a ticket id, and those
// still referenced by a message (a merged case keeps the id of its old ticket
// on the files it brought along). It returns false when there is nothing to match.
func ticketAttachmentFilter(tickets []models.Ticket) (bson.M, bool) {
	var ticketIDs []string
	var attachmentIDs []bson.ObjectID
	for _, t := range tickets {
		if t.ID != "" {
			ticketIDs = append(ticketIDs, t.ID)
		}
		for _, m := range t.Messages {
			for _, att := range m.Attachments {
				if att.AttachmentID == "" {
					continue
				}
				if aid, err := bson.ObjectIDFromHex(att.AttachmentID); err == nil {
					attachmentIDs = append(attachmentIDs, aid)
				}
			}
		}
	}

	var clauses bson.A
	if len(ticketIDs) > 0 {
		clauses = append(clauses, bson.M{"ticket_id": bson.M{"$in": ticketIDs}})
	}
	if len(attachmentIDs) > 0 {
		clauses = append(clauses, bson.M{"_id": bson.M{"$in": attachmentIDs}})
	}
	if len(clauses) == 0 {
		return nil, false
	}
	return bson.M{"$or": clauses}, true
}

// deleteTicketAttachments removes the stored files of tickets that have just
// been deleted. It is best-effort: the cases are already gone, so a failure is
// logged and not returned.
func (h *handlers) deleteTicketAttachments(ctx context.Context, tickets []models.Ticket) {
	filter, ok := ticketAttachmentFilter(tickets)
	if !ok {
		return
	}
	if _, err := h.db.Attachments().DeleteMany(ctx, filter); err != nil {
		slog.Warn("failed to delete attachment docs of deleted tickets", "tickets", len(tickets), "error", err)
	}
}

func outgoingFromUploads(uploads []replyUpload) []email.OutgoingAttachment {
	out := make([]email.OutgoingAttachment, 0, len(uploads))
	for _, up := range uploads {
		out = append(out, email.OutgoingAttachment{Filename: up.Filename, ContentType: up.ContentType, Data: up.Data})
	}
	return out
}

// findTicketAttachment loads a stored file only if it belongs to the ticket,
// so a reference copied from another case cannot reach that case's files.
func (h *handlers) findTicketAttachment(ctx context.Context, ticketID, attachmentID string) (models.Attachment, error) {
	var stored models.Attachment
	aid, err := bson.ObjectIDFromHex(attachmentID)
	if err != nil {
		return stored, fmt.Errorf("invalid attachment id %q", attachmentID)
	}
	err = h.db.Attachments().FindOne(ctx, bson.M{"_id": aid, "ticket_id": ticketID}).Decode(&stored)
	return stored, err
}

// loadOutgoingAttachments reads the stored bytes of a message's attachments so
// the message can be sent again.
func (h *handlers) loadOutgoingAttachments(ctx context.Context, ticketID string, atts []models.MessageAttachment) ([]email.OutgoingAttachment, error) {
	var out []email.OutgoingAttachment
	for _, att := range atts {
		data := att.Data
		filename, contentType := att.Filename, att.ContentType
		if len(data) == 0 && att.AttachmentID != "" {
			stored, err := h.findTicketAttachment(ctx, ticketID, att.AttachmentID)
			if err != nil {
				return nil, fmt.Errorf("attachment %q not found: %w", att.Filename, err)
			}
			data = stored.Data
			if filename == "" {
				filename = stored.Filename
			}
			if contentType == "" {
				contentType = stored.ContentType
			}
		}
		if len(data) == 0 {
			continue
		}
		out = append(out, email.OutgoingAttachment{Filename: filename, ContentType: contentType, Data: data})
	}
	return out, nil
}
