package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/helpdesk/backend/internal/api"
	"github.com/helpdesk/backend/internal/email"
	"github.com/helpdesk/backend/internal/models"
	"github.com/helpdesk/backend/internal/notify"
	"github.com/helpdesk/backend/internal/store"
	"github.com/helpdesk/backend/internal/version"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	mongoURI := envOr("MONGO_URI", "mongodb://localhost:27017")
	dbName := envOr("MONGO_DB", "helpdesk")
	listenAddr := envOr("LISTEN_ADDR", ":8080")

	api.InitJWTSecret(os.Getenv("JWT_SECRET"))
	if err := api.InitTrustedProxies(os.LookupEnv("TRUSTED_PROXIES")); err != nil {
		slog.Error("invalid TRUSTED_PROXIES", "error", err)
		os.Exit(1)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	db, err := store.Connect(ctx, mongoURI, dbName)
	if err != nil {
		slog.Error("failed to connect to MongoDB", "error", err)
		os.Exit(1)
	}
	defer db.Disconnect(context.Background())

	slog.Info("connected to MongoDB", "uri", mongoURI, "db", dbName)

	if err := db.InitTicketCounter(ctx, 1000); err != nil {
		slog.Error("failed to init ticket counter", "error", err)
		os.Exit(1)
	}

	if err := db.BackfillTicketNumbers(ctx); err != nil {
		slog.Error("failed to backfill ticket numbers", "error", err)
		os.Exit(1)
	}

	if err := db.BackfillRequesterNames(ctx); err != nil {
		slog.Error("failed to backfill requester names", "error", err)
		os.Exit(1)
	}

	// Repairing text scans every ticket, so it gets its own budget. A failure
	// only costs the search index, so it must not stop startup.
	sanitizeCtx, cancelSanitize := context.WithTimeout(context.Background(), 5*time.Minute)
	sanitizeErr := db.SanitizeTicketText(sanitizeCtx)
	cancelSanitize()
	if sanitizeErr != nil {
		slog.Error("failed to sanitize ticket text; search index may not build", "error", sanitizeErr)
	}

	// The steps below are fatal, so they need a deadline of their own: the
	// repair above may have consumed all the wall time of the connect context.
	setupCtx, cancelSetup := context.WithTimeout(context.Background(), time.Minute)
	defer cancelSetup()

	if err := db.EnsureIndexes(setupCtx); err != nil {
		slog.Error("failed to create indexes", "error", err)
		os.Exit(1)
	}

	if err := db.EnsureDefaultAdmin(setupCtx, os.Getenv("INIT_PASSWORD")); err != nil {
		slog.Error("failed to ensure default admin", "error", err)
		os.Exit(1)
	}

	if err := db.RunMigrations(setupCtx); err != nil {
		slog.Error("failed to run migrations", "error", err)
		os.Exit(1)
	}

	// Without it some older attachments cannot be downloaded, but the server
	// still works, and the backfill is retried on the next start.
	backfillCtx, cancelBackfill := context.WithTimeout(context.Background(), 5*time.Minute)
	if err := db.BackfillAttachmentTicketIDs(backfillCtx); err != nil {
		slog.Error("failed to assign attachments to their cases", "error", err)
	}
	if err := db.ResetGuessableOIDCPasswords(backfillCtx); err != nil {
		slog.Error("failed to replace guessable single sign-on passwords; retrying at next start", "error", err)
	}
	if err := db.BackfillClosedAt(backfillCtx); err != nil {
		slog.Error("failed to backfill closed_at on closed cases", "error", err)
	}
	cancelBackfill()

	apiRouter := api.NewRouter(db)
	frontend := frontendHandler()

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Route /api/ requests to the API, everything else to the embedded frontend.
		if strings.HasPrefix(r.URL.Path, "/api/") {
			apiRouter.ServeHTTP(w, r)
			return
		}
		frontend.ServeHTTP(w, r)
	})

	srv := &http.Server{
		Addr:         listenAddr,
		Handler:      handler,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	go func() {
		slog.Info("server starting", "addr", listenAddr, "version", version.Get())
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			slog.Error("server error", "error", err)
			os.Exit(1)
		}
	}()

	// Start background email poller
	stopPoller := make(chan struct{})
	go pollEmails(db, stopPoller)

	// Start background retention worker
	stopRetention := make(chan struct{})
	go runRetention(db, stopRetention)

	// Start background worker that brings parked cases back
	stopUnpark := make(chan struct{})
	go runUnpark(db, stopUnpark)

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	close(stopPoller)
	close(stopRetention)
	close(stopUnpark)
	slog.Info("shutting down server")
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutdownCancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		slog.Error("server forced shutdown", "error", err)
	}
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func pollEmails(db *store.DB, stop <-chan struct{}) {
	const defaultInterval = 60 * time.Second

	for {
		// Load all mailboxes
		ctx := context.Background()
		cur, err := db.Mailboxes().Find(ctx, bson.M{
			"email.imap_host": bson.M{"$ne": ""},
			"enabled":         true,
		})
		if err != nil {
			select {
			case <-stop:
				return
			case <-time.After(defaultInterval):
				continue
			}
		}

		var mailboxes []models.Mailbox
		if err := cur.All(ctx, &mailboxes); err != nil || len(mailboxes) == 0 {
			cur.Close(ctx)
			select {
			case <-stop:
				return
			case <-time.After(defaultInterval):
				continue
			}
		}
		cur.Close(ctx)

		minInterval := defaultInterval
		for _, mb := range mailboxes {
			fetchCtx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			result, fetchErr := email.FetchEmails(fetchCtx, mb.Email, db, mb.ID, mb.LastFetchedAt)
			cancel()
			if fetchErr != nil {
				slog.Error("background email fetch failed", "mailbox", mb.Name, "error", fetchErr)
			} else if result.Count > 0 {
				slog.Info("background email fetch", "mailbox", mb.Name, "created", result.Created, "updated", result.Updated)
				if result.Created > 0 || result.Updated > 0 {
					go notify.SendUserNotifications(db, mb, result)
				}
			}

			interval := time.Duration(mb.Email.PollIntervalSeconds) * time.Second
			if interval > 0 && interval < minInterval {
				minInterval = interval
			}
		}

		select {
		case <-stop:
			return
		case <-time.After(minInterval):
		}
	}
}

func runUnpark(db *store.DB, stop <-chan struct{}) {
	const unparkInterval = 24 * time.Hour

	for {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		count, err := api.RunUnpark(ctx, db, time.Now())
		cancel()
		if err != nil {
			slog.Error("unparking cases failed", "error", err)
		}
		if count > 0 {
			slog.Info("parked cases back to active", "count", count)
		}

		select {
		case <-stop:
			return
		case <-time.After(unparkInterval):
		}
	}
}

func runRetention(db *store.DB, stop <-chan struct{}) {
	const retentionInterval = time.Hour

	for {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
		result, err := api.RunRetention(ctx, db, time.Now())
		cancel()
		if err != nil {
			slog.Error("retention sweep failed", "error", err)
		} else if result.Deleted > 0 || result.Failed > 0 {
			slog.Info("retention sweep finished",
				"days", result.Days,
				"matched", result.Matched,
				"deleted", result.Deleted,
				"mail_purged", result.MailPurged,
				"failed", result.Failed,
			)
		}

		select {
		case <-stop:
			return
		case <-time.After(retentionInterval):
		}
	}
}
