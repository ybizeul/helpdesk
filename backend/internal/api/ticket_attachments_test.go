package api

import (
	"reflect"
	"testing"

	"github.com/helpdesk/backend/internal/models"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestTicketAttachmentFilter(t *testing.T) {
	if _, ok := ticketAttachmentFilter(nil); ok {
		t.Fatal("no tickets should give no filter")
	}

	aid := bson.NewObjectID()
	tickets := []models.Ticket{
		{ID: "t1", Messages: []models.Message{{Attachments: []models.MessageAttachment{
			{AttachmentID: aid.Hex()},
			{AttachmentID: ""},
			{AttachmentID: "not-hex"},
		}}}},
		{ID: "t2"},
	}
	got, ok := ticketAttachmentFilter(tickets)
	if !ok {
		t.Fatal("expected a filter")
	}
	want := bson.M{"$or": bson.A{
		bson.M{"ticket_id": bson.M{"$in": []string{"t1", "t2"}}},
		bson.M{"_id": bson.M{"$in": []bson.ObjectID{aid}}},
	}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("filter = %#v, want %#v", got, want)
	}
}
