package api

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/helpdesk/backend/internal/models"
	"github.com/helpdesk/backend/internal/store"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// RetentionResult summarizes a single retention sweep.
type RetentionResult struct {
	Enabled    bool
	Days       int
	Matched    int
	Deleted    int
	MailPurged int
	Failed     int
}

// RunRetention deletes closed cases whose closed_at is older than the configured
// retention period, after permanently deleting their messages from the mail
// servers. When retention is disabled (or days < 1), closed cases are kept
// forever.
//
// Cases are processed per mailbox. If purging mail from a mailbox's IMAP server
// fails, those cases are left in the database so the next sweep can retry
// purging their emails before deleting them.
func RunRetention(ctx context.Context, db *store.DB, now time.Time) (RetentionResult, error) {
	var s models.Settings
	if err := db.Settings().FindOne(ctx, bson.M{"_id": "global"}).Decode(&s); err != nil {
		// No settings document yet: retention is disabled by default.
		return RetentionResult{}, nil
	}
	if !s.Retention.Enabled || s.Retention.Days < 1 {
		return RetentionResult{Enabled: s.Retention.Enabled, Days: s.Retention.Days}, nil
	}

	result := RetentionResult{
		Enabled: true,
		Days:    s.Retention.Days,
	}

	cutoff := now.Add(-time.Duration(s.Retention.Days) * 24 * time.Hour)
	filter := bson.M{
		"status": models.TicketStatusClosed,
		"$or": bson.A{
			bson.M{"closed_at": bson.M{"$lte": cutoff}},
			bson.M{
				"closed_at":  bson.M{"$exists": false},
				"updated_at": bson.M{"$lte": cutoff},
			},
		},
	}

	opts := options.Find().SetProjection(bson.M{
		"messages.raw_email":        0,
		"messages.html":             0,
		"messages.attachments.data": 0,
	})
	cur, err := db.Tickets().Find(ctx, filter, opts)
	if err != nil {
		return result, fmt.Errorf("find expired closed tickets: %w", err)
	}
	var expired []models.Ticket
	if err := cur.All(ctx, &expired); err != nil {
		cur.Close(ctx)
		return result, fmt.Errorf("decode expired closed tickets: %w", err)
	}
	cur.Close(ctx)

	result.Matched = len(expired)
	if len(expired) == 0 {
		return result, nil
	}

	byMailbox := map[string][]models.Ticket{}
	for _, t := range expired {
		byMailbox[t.MailboxID] = append(byMailbox[t.MailboxID], t)
	}

	h := &handlers{db: db}
	for mailboxID, group := range byMailbox {
		ids := mailMessageIDs(group)
		if len(ids) > 0 && mailboxID != "" {
			var mb models.Mailbox
			oid, err := bson.ObjectIDFromHex(mailboxID)
			if err == nil {
				err = db.Mailboxes().FindOne(ctx, bson.M{"_id": oid}).Decode(&mb)
			}
			if err == nil && mb.Email.IMAPHost != "" {
				n, err := purgeMailFunc(ctx, mb.Email, ids)
				if err != nil {
					slog.Error("retention: failed to purge mail from server; keeping cases for retry",
						"mailbox", mb.Name, "cases", len(group), "error", err)
					result.Failed += len(group)
					continue
				}
				result.MailPurged += n
			}
		}

		oids := make([]bson.ObjectID, 0, len(group))
		for _, t := range group {
			if oid, err := bson.ObjectIDFromHex(t.ID); err == nil {
				oids = append(oids, oid)
			}
		}
		if len(oids) == 0 {
			continue
		}

		// Require status == closed at delete time in case a ticket was reopened
		// while mail was being purged.
		res, err := db.Tickets().DeleteMany(ctx, bson.M{
			"_id":    bson.M{"$in": oids},
			"status": models.TicketStatusClosed,
		})
		if err != nil {
			slog.Error("retention: failed to delete expired cases", "mailbox_id", mailboxID, "cases", len(group), "error", err)
			result.Failed += len(group)
			continue
		}
		result.Deleted += int(res.DeletedCount)
		h.deleteTicketAttachments(ctx, group)
	}

	return result, nil
}
