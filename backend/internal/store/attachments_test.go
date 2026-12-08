package store

import (
	"reflect"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestAttachmentOwnerFixes(t *testing.T) {
	unowned := bson.NewObjectID()
	fromMerged := bson.NewObjectID()
	alreadyOwned := bson.NewObjectID()
	otherCase := bson.NewObjectID()
	missing := bson.NewObjectID()

	live := map[string]struct{}{"t1": {}, "t2": {}}
	owners := map[bson.ObjectID]string{
		unowned:      "",
		fromMerged:   "merged-away",
		alreadyOwned: "t1",
		otherCase:    "t2",
	}
	refs := []attachmentRef{
		{TicketID: "t1", FileID: unowned},
		{TicketID: "t1", FileID: fromMerged},
		{TicketID: "t1", FileID: alreadyOwned},
		{TicketID: "t1", FileID: otherCase},
		{TicketID: "t1", FileID: missing},
		{TicketID: "t2", FileID: unowned},
	}

	got := attachmentOwnerFixes(live, owners, refs)
	want := map[string][]bson.ObjectID{"t1": {unowned, fromMerged}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("attachmentOwnerFixes() = %v, want %v", got, want)
	}
}

func TestGuessableOIDCPasswords(t *testing.T) {
	createdAt := time.Date(2026, time.March, 4, 10, 20, 30, 450_000_000, time.FixedZone("CET", 3600))
	got := guessableOIDCPasswords(createdAt)
	want := []string{"oidc-20260304092030", "oidc-20260304092029"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("guessableOIDCPasswords() = %v, want %v", got, want)
	}
	if !VerifyPassword(want[1], HashPassword(want[1])) {
		t.Fatal("hash round trip failed")
	}
	if RandomPassword() == RandomPassword() {
		t.Fatal("random passwords repeat")
	}
}
