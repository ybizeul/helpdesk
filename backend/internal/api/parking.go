package api

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/helpdesk/backend/internal/models"
	"github.com/helpdesk/backend/internal/store"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// maxParkDays bounds the parking period to about ten years.
const maxParkDays = 3650

// systemSender is the "from" of private notes written by Helpdesk itself.
const systemSender = "system"

func validateParkDays(days int) error {
	if days < 1 || days > maxParkDays {
		return fmt.Errorf("park_days must be between 1 and %d to park a case", maxParkDays)
	}
	return nil
}

// setParkFields records in set how long a case is parked, starting at now.
func setParkFields(set bson.M, days int, now time.Time) {
	set["parked_days"] = days
	set["parked_until"] = now.Add(time.Duration(days) * 24 * time.Hour)
}

func unparkNote(days int, now time.Time) models.Message {
	unit := "days"
	if days == 1 {
		unit = "day"
	}
	body := fmt.Sprintf("Case back to active after being parked %d %s", days, unit)
	return models.Message{
		From:      systemSender,
		Body:      body,
		HTML:      "<p>" + body + "</p>",
		Private:   true,
		CreatedAt: now,
	}
}

// RunUnpark makes active again every parked case whose period has passed, and
// adds a private note saying so. It returns how many cases it brought back.
// Cases parked without a period stay parked.
func RunUnpark(ctx context.Context, db *store.DB, now time.Time) (int, error) {
	due := bson.M{
		"status":       models.TicketStatusParked,
		"parked_until": bson.M{"$lte": now},
	}
	cur, err := db.Tickets().Find(ctx, due, options.Find().SetProjection(bson.M{"parked_days": 1}))
	if err != nil {
		return 0, fmt.Errorf("find cases to unpark: %w", err)
	}
	var cases []struct {
		ID         bson.ObjectID `bson:"_id"`
		ParkedDays int           `bson:"parked_days"`
	}
	if err := cur.All(ctx, &cases); err != nil {
		return 0, fmt.Errorf("decode cases to unpark: %w", err)
	}

	count := 0
	var errs []error
	for _, c := range cases {
		// Repeat the due conditions so that a case changed or parked again in
		// the meantime is left alone, and the note is never added twice.
		res, err := db.Tickets().UpdateOne(ctx, bson.M{
			"_id":          c.ID,
			"status":       due["status"],
			"parked_until": due["parked_until"],
		}, bson.M{
			"$set":   bson.M{"status": models.TicketStatusActive, "updated_at": now},
			"$unset": bson.M{"parked_until": "", "parked_days": ""},
			"$push":  bson.M{"messages": unparkNote(c.ParkedDays, now)},
		})
		if err != nil {
			slog.Error("failed to unpark case", "id", c.ID.Hex(), "error", err)
			errs = append(errs, err)
			continue
		}
		count += int(res.ModifiedCount)
	}
	return count, errors.Join(errs...)
}
