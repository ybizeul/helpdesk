package api

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/helpdesk/backend/internal/store"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// orphanGracePeriod keeps files that are too recent to judge. A received file
// is stored before its case is created, and a reply upload before its message
// is saved, so a young file without a reference may still be in flight.
const orphanGracePeriod = time.Hour

const orphanDeleteBatch = 500

// orphanAttachmentResult is what the cleanup reports back.
type orphanAttachmentResult struct {
	Orphans int   `json:"orphans"`
	Bytes   int64 `json:"bytes"`
	Deleted int   `json:"deleted"`
	DryRun  bool  `json:"dry_run"`
}

// cleanupOrphanAttachments finds the files in the attachments collection that
// no message refers to any more, and deletes them unless dryRun is set.
//
// A file is kept when any message of any case lists its id. The ticket_id on
// the file is not used: older files received with a new case were stored
// without one, and older files of merged cases carry the id of a case that no
// longer exists.
// Cases deleted before the cleanup of deleted cases existed left files behind,
// and so did a re-parse of the original emails, which replaces the references.
func cleanupOrphanAttachments(ctx context.Context, db *store.DB, dryRun bool, now time.Time) (orphanAttachmentResult, error) {
	result := orphanAttachmentResult{DryRun: dryRun}

	// Referenced ids first: a file stored after this point is also younger than
	// the grace period, so it is never judged.
	referenced := map[bson.ObjectID]struct{}{}
	cur, err := db.Tickets().Aggregate(ctx, []bson.D{
		{{Key: "$project", Value: bson.M{"messages.attachments.attachment_id": 1}}},
		{{Key: "$unwind", Value: "$messages"}},
		{{Key: "$unwind", Value: "$messages.attachments"}},
		{{Key: "$match", Value: bson.M{"messages.attachments.attachment_id": bson.M{"$exists": true, "$ne": ""}}}},
		{{Key: "$project", Value: bson.M{"_id": 0, "id": "$messages.attachments.attachment_id"}}},
	})
	if err != nil {
		return result, fmt.Errorf("list referenced attachments: %w", err)
	}
	defer cur.Close(ctx)
	for cur.Next(ctx) {
		var row struct {
			ID string `bson:"id"`
		}
		if err := cur.Decode(&row); err != nil {
			return result, fmt.Errorf("decode referenced attachment: %w", err)
		}
		if oid, err := bson.ObjectIDFromHex(row.ID); err == nil {
			referenced[oid] = struct{}{}
		}
	}
	if err := cur.Err(); err != nil {
		return result, fmt.Errorf("list referenced attachments: %w", err)
	}

	// Then walk the files, without their bytes. A file without a date counts as old.
	files, err := db.Attachments().Find(ctx,
		bson.M{"created_at": bson.M{"$not": bson.M{"$gte": now.Add(-orphanGracePeriod)}}},
		options.Find().SetProjection(bson.M{"_id": 1, "size": 1}),
	)
	if err != nil {
		return result, fmt.Errorf("list attachments: %w", err)
	}
	defer files.Close(ctx)

	var orphans []bson.ObjectID
	for files.Next(ctx) {
		var f struct {
			ID   bson.ObjectID `bson:"_id"`
			Size int64         `bson:"size"`
		}
		if err := files.Decode(&f); err != nil {
			return result, fmt.Errorf("decode attachment: %w", err)
		}
		if _, ok := referenced[f.ID]; ok {
			continue
		}
		orphans = append(orphans, f.ID)
		result.Bytes += f.Size
	}
	if err := files.Err(); err != nil {
		return result, fmt.Errorf("list attachments: %w", err)
	}
	result.Orphans = len(orphans)

	if dryRun {
		return result, nil
	}
	for start := 0; start < len(orphans); start += orphanDeleteBatch {
		end := min(start+orphanDeleteBatch, len(orphans))
		res, err := db.Attachments().DeleteMany(ctx, bson.M{"_id": bson.M{"$in": orphans[start:end]}})
		if err != nil {
			return result, fmt.Errorf("delete attachments: %w", err)
		}
		result.Deleted += int(res.DeletedCount)
	}
	return result, nil
}

// cleanupAttachments is the admin button that removes orphaned files. Use
// ?dry_run=true to count them without deleting.
func (h *handlers) cleanupAttachments(w http.ResponseWriter, r *http.Request) {
	if !requireAdmin(r) {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "admin role required")
		return
	}
	dryRun := r.URL.Query().Get("dry_run") == "true"

	result, err := cleanupOrphanAttachments(r.Context(), h.db, dryRun, time.Now())
	if err != nil {
		slog.Error("attachment cleanup failed", "error", err)
		writeError(w, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}
	if !dryRun {
		slog.Info("orphan attachments deleted", "deleted", result.Deleted, "bytes", result.Bytes)
	}
	writeJSON(w, http.StatusOK, result)
}
