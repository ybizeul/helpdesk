package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"

	"github.com/helpdesk/backend/internal/models"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

func TestRequireAdminForOwnerAssignment(t *testing.T) {
	tests := []struct {
		name   string
		claims *jwtClaims
		want   bool
	}{
		{name: "missing claims", want: false},
		{name: "agent", claims: &jwtClaims{Role: string(models.RoleAgent)}, want: false},
		{name: "administrator", claims: &jwtClaims{Role: string(models.RoleAdmin)}, want: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			request := httptest.NewRequest("PUT", "/api/v1/tickets/ticket-id/owner", nil)
			if tt.claims != nil {
				request = request.WithContext(context.WithValue(request.Context(), claimsKey, tt.claims))
			}
			if got := requireAdmin(request); got != tt.want {
				t.Fatalf("requireAdmin() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestValidateTicketOwner(t *testing.T) {
	tests := []struct {
		name      string
		user      *models.User
		mailboxID string
		wantErr   error
	}{
		{name: "missing user", wantErr: errOwnerNotFound},
		{
			name:      "administrator has global access",
			user:      &models.User{Role: models.RoleAdmin},
			mailboxID: "mailbox-a",
		},
		{
			name:      "agent has mailbox access",
			user:      &models.User{Role: models.RoleAgent, Mailboxes: []string{"mailbox-a", "mailbox-b"}},
			mailboxID: "mailbox-b",
		},
		{
			name:      "agent lacks mailbox access",
			user:      &models.User{Role: models.RoleAgent, Mailboxes: []string{"mailbox-a"}},
			mailboxID: "mailbox-b",
			wantErr:   errOwnerMailboxAccess,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateTicketOwner(tt.user, tt.mailboxID)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("validateTicketOwner() error = %v, want %v", err, tt.wantErr)
			}
		})
	}
}

func TestOwnerAssignmentUpdate(t *testing.T) {
	now := time.Date(2026, time.September, 9, 19, 0, 0, 0, time.UTC)
	want := mongo.Pipeline{
		bson.D{{Key: "$set", Value: bson.D{
			{Key: "owner_id", Value: "user-id"},
			{Key: "updated_at", Value: now},
			{Key: "status", Value: bson.D{{Key: "$cond", Value: bson.A{
				bson.D{{Key: "$eq", Value: bson.A{"$status", models.TicketStatusUnassigned}}},
				models.TicketStatusActive,
				"$status",
			}}}},
		}}},
	}
	if got := ownerAssignmentUpdate("user-id", now); !reflect.DeepEqual(got, want) {
		t.Fatalf("ownerAssignmentUpdate() = %#v, want %#v", got, want)
	}
}

func TestTicketUpdateFieldsIgnoresUnlistedFields(t *testing.T) {
	now := time.Date(2026, time.December, 6, 12, 0, 0, 0, time.UTC)
	var body ticketUpdateRequest
	raw := `{
		"subject": "  Allowed subject ",
		"owner_id": "attacker-selected-owner",
		"mailbox_id": "other-mailbox",
		"messages.0.attachments": [{"attachment_id": "0123456789abcdef01234567"}],
		"messages": []
	}`
	if err := json.Unmarshal([]byte(raw), &body); err != nil {
		t.Fatal(err)
	}
	got, err := ticketUpdateFields(body, now)
	if err != nil {
		t.Fatal(err)
	}
	want := bson.M{"subject": "Allowed subject", "updated_at": now}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ticketUpdateFields() = %#v, want %#v", got, want)
	}
}

func TestTicketUpdateFieldsValidates(t *testing.T) {
	now := time.Now()
	empty := "  "
	badStatus := models.TicketStatus("deleted")
	badPriority := models.TicketPriority("asap")
	for name, body := range map[string]ticketUpdateRequest{
		"empty subject": {Subject: &empty},
		"bad status":    {Status: &badStatus},
		"bad priority":  {Priority: &badPriority},
	} {
		if _, err := ticketUpdateFields(body, now); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}

	status := models.TicketStatusClosed
	priority := models.PriorityHigh
	got, err := ticketUpdateFields(ticketUpdateRequest{Status: &status, Priority: &priority, Tags: &[]string{"vip"}}, now)
	if err != nil {
		t.Fatal(err)
	}
	want := bson.M{"status": status, "priority": priority, "tags": []string{"vip"}, "updated_at": now}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ticketUpdateFields() = %#v, want %#v", got, want)
	}
}
