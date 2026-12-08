package api

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/helpdesk/backend/internal/models"
	"github.com/helpdesk/backend/internal/store"
	"go.mongodb.org/mongo-driver/v2/bson"
)

// Needs a MongoDB: HELPDESK_TEST_MONGO=mongodb://localhost:27017 go test ./internal/api
func TestCleanupOrphanAttachments(t *testing.T) {
	uri := os.Getenv("HELPDESK_TEST_MONGO")
	if uri == "" {
		t.Skip("HELPDESK_TEST_MONGO not set")
	}
	ctx := context.Background()
	dbName := "helpdesk_test_" + bson.NewObjectID().Hex()
	db, err := store.Connect(ctx, uri, dbName)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Disconnect(ctx)
	defer db.Attachments().Database().Drop(ctx)

	now := time.Now()
	old := now.Add(-48 * time.Hour)
	insert := func(ticketID string, created time.Time) bson.ObjectID {
		res, err := db.Attachments().InsertOne(ctx, models.Attachment{
			TicketID: ticketID, Filename: "f.txt", Size: 10, Data: []byte("0123456789"), CreatedAt: created,
		})
		if err != nil {
			t.Fatal(err)
		}
		return res.InsertedID.(bson.ObjectID)
	}

	keptNoTicketID := insert("", old)        // received with a new case: no ticket id
	keptMergedStale := insert("gone", old)   // merged case: stale ticket id
	orphanOld := insert("deleted-case", old) // left by a deleted case
	orphanNoID := insert("", old)
	youngOrphan := insert("", now.Add(-time.Minute)) // maybe still in flight

	_, err = db.Tickets().InsertOne(ctx, models.Ticket{
		Subject: "kept",
		Messages: []models.Message{
			{Body: "a", Attachments: []models.MessageAttachment{{AttachmentID: keptNoTicketID.Hex()}}},
			{Body: "b", Attachments: []models.MessageAttachment{{AttachmentID: keptMergedStale.Hex()}, {Filename: "inline", Data: []byte("x")}}},
			{Body: "no attachments"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	count := func() int64 {
		n, _ := db.Attachments().CountDocuments(ctx, bson.M{})
		return n
	}

	dry, err := cleanupOrphanAttachments(ctx, db, true, now)
	if err != nil {
		t.Fatal(err)
	}
	if dry.Orphans != 2 || dry.Bytes != 20 || dry.Deleted != 0 || count() != 5 {
		t.Fatalf("dry run = %+v, count %d", dry, count())
	}

	res, err := cleanupOrphanAttachments(ctx, db, false, now)
	if err != nil {
		t.Fatal(err)
	}
	if res.Orphans != 2 || res.Deleted != 2 || count() != 3 {
		t.Fatalf("run = %+v, count %d", res, count())
	}
	for _, id := range []bson.ObjectID{orphanOld, orphanNoID} {
		if n, _ := db.Attachments().CountDocuments(ctx, bson.M{"_id": id}); n != 0 {
			t.Errorf("orphan %s still present", id.Hex())
		}
	}
	for _, id := range []bson.ObjectID{keptNoTicketID, keptMergedStale, youngOrphan} {
		if n, _ := db.Attachments().CountDocuments(ctx, bson.M{"_id": id}); n != 1 {
			t.Errorf("file %s was deleted", id.Hex())
		}
	}

	// Once the grace period has passed, the young unreferenced file goes too.
	res, err = cleanupOrphanAttachments(ctx, db, false, now.Add(2*time.Hour))
	if err != nil || res.Deleted != 1 || count() != 2 {
		t.Fatalf("later run = %+v, err %v, count %d", res, err, count())
	}
}
