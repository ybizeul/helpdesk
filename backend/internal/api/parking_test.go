package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/helpdesk/backend/internal/models"
	"github.com/helpdesk/backend/internal/store"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestUnparkNote(t *testing.T) {
	now := time.Now()
	for days, want := range map[int]string{
		1: "Case back to active after being parked 1 day",
		5: "Case back to active after being parked 5 days",
	} {
		n := unparkNote(days, now)
		if n.Body != want || !n.Private {
			t.Errorf("unparkNote(%d) = %q private=%v, want %q private", days, n.Body, n.Private, want)
		}
	}
}

func TestTicketUpdateFieldsParking(t *testing.T) {
	now := time.Now()
	parked := models.TicketStatusParked
	for _, days := range []int{-1, 0, maxParkDays + 1} {
		if _, err := ticketUpdateFields(ticketUpdateRequest{Status: &parked, ParkDays: days}, now); err == nil {
			t.Errorf("parking for %d days was accepted", days)
		}
	}
	set, err := ticketUpdateFields(ticketUpdateRequest{Status: &parked, ParkDays: 3}, now)
	if err != nil {
		t.Fatal(err)
	}
	if set["parked_days"] != 3 || set["parked_until"] != now.Add(72*time.Hour) {
		t.Errorf("set = %v, want 3 days from now", set)
	}
}

func insertParkingCase(t *testing.T, db *store.DB, number int, tk models.Ticket) bson.ObjectID {
	t.Helper()
	tk.Number = number
	tk.Messages = []models.Message{}
	res, err := db.Tickets().InsertOne(context.Background(), tk)
	if err != nil {
		t.Fatal(err)
	}
	return res.InsertedID.(bson.ObjectID)
}

func loadParkingCase(t *testing.T, db *store.DB, oid bson.ObjectID) models.Ticket {
	t.Helper()
	var tk models.Ticket
	if err := db.Tickets().FindOne(context.Background(), bson.M{"_id": oid}).Decode(&tk); err != nil {
		t.Fatal(err)
	}
	return tk
}

func TestParkingEndpoints(t *testing.T) {
	db := openRetentionTestDB(t)
	h := &handlers{db: db}
	oid := insertParkingCase(t, db, 4001, models.Ticket{Status: models.TicketStatusActive})
	id := oid.Hex()

	routes := map[string]func(status string, days int) int{
		"status": func(status string, days int) int {
			req := adminRequest(http.MethodPut, "/", map[string]any{"status": status, "park_days": days})
			req.SetPathValue("id", id)
			rec := httptest.NewRecorder()
			h.changeTicketStatus(rec, req)
			return rec.Code
		},
		"update": func(status string, days int) int {
			req := adminRequest(http.MethodPut, "/", map[string]any{"status": status, "park_days": days})
			req.SetPathValue("id", id)
			rec := httptest.NewRecorder()
			h.updateTicket(rec, req)
			return rec.Code
		},
		"bulk": func(status string, days int) int {
			rec := httptest.NewRecorder()
			h.bulkTicketAction(rec, adminRequest(http.MethodPost, "/", map[string]any{
				"ids": []string{id}, "action": "set_status", "status": status, "park_days": days,
			}))
			return rec.Code
		},
	}
	for name, call := range routes {
		t.Run(name, func(t *testing.T) {
			if code := call("parked", 0); code != http.StatusBadRequest {
				t.Fatalf("parking without a period = %d, want 400", code)
			}
			for _, leave := range []string{"active", "closed"} {
				if code := call("parked", 5); code >= 300 {
					t.Fatalf("park = %d", code)
				}
				tk := loadParkingCase(t, db, oid)
				if tk.Status != models.TicketStatusParked || tk.ParkedDays != 5 || tk.ParkedUntil == nil {
					t.Fatalf("after park: %+v", tk)
				}
				if d := time.Until(*tk.ParkedUntil); d < 119*time.Hour || d > 120*time.Hour {
					t.Fatalf("parked for %v, want 5 days", d)
				}
				if code := call(leave, 0); code >= 300 {
					t.Fatalf("%s = %d", leave, code)
				}
				tk = loadParkingCase(t, db, oid)
				if string(tk.Status) != leave || tk.ParkedDays != 0 || tk.ParkedUntil != nil {
					t.Fatalf("after %s: %+v", leave, tk)
				}
			}
		})
	}
}

func TestRunUnpark(t *testing.T) {
	db := openRetentionTestDB(t)
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Second)
	past, future := now.Add(-time.Minute), now.Add(time.Minute)

	due := insertParkingCase(t, db, 5001, models.Ticket{Status: models.TicketStatusParked, ParkedDays: 5, ParkedUntil: &past})
	untouched := []bson.ObjectID{
		insertParkingCase(t, db, 5002, models.Ticket{Status: models.TicketStatusParked, ParkedDays: 5, ParkedUntil: &future}),
		insertParkingCase(t, db, 5003, models.Ticket{Status: models.TicketStatusParked}),
		insertParkingCase(t, db, 5004, models.Ticket{Status: models.TicketStatusClosed, ParkedDays: 5, ParkedUntil: &past}),
	}

	for i, want := range []int{1, 0} {
		n, err := RunUnpark(ctx, db, now)
		if err != nil || n != want {
			t.Fatalf("run %d: unparked %d (err %v), want %d", i, n, err, want)
		}
	}

	tk := loadParkingCase(t, db, due)
	if tk.Status != models.TicketStatusActive || tk.ParkedUntil != nil || tk.ParkedDays != 0 {
		t.Fatalf("due case: %+v", tk)
	}
	if len(tk.Messages) != 1 || !tk.Messages[0].Private || tk.Messages[0].Body != "Case back to active after being parked 5 days" {
		t.Fatalf("due case notes: %+v", tk.Messages)
	}
	for _, oid := range untouched {
		tk := loadParkingCase(t, db, oid)
		if tk.Status == models.TicketStatusActive || len(tk.Messages) != 0 {
			t.Errorf("case %d should not have changed: %+v", tk.Number, tk)
		}
	}
}
