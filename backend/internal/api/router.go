package api

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/helpdesk/backend/internal/store"
)

func NewRouter(db *store.DB) http.Handler {
	mux := http.NewServeMux()

	h := &handlers{db: db}

	// Tickets
	mux.HandleFunc("GET /api/v1/tickets", h.listTickets)
	mux.HandleFunc("POST /api/v1/tickets", h.createTicket)
	mux.HandleFunc("GET /api/v1/tickets/{id}", h.getTicket)
	mux.HandleFunc("PUT /api/v1/tickets/{id}", h.updateTicket)
	mux.HandleFunc("DELETE /api/v1/tickets/{id}", h.deleteTicket)
	mux.HandleFunc("POST /api/v1/tickets/{id}/reply", h.replyTicket)
	mux.HandleFunc("POST /api/v1/tickets/{id}/note", h.addNote)
	mux.HandleFunc("POST /api/v1/tickets/{id}/retry-send", h.retrySend)
	mux.HandleFunc("POST /api/v1/tickets/{id}/hupload/share", h.createOrGetHuploadShare)
	mux.HandleFunc("GET /api/v1/tickets/{id}/hupload/items", h.listHuploadItems)
	mux.HandleFunc("PUT /api/v1/tickets/{id}/assign", h.assignTicket)
	mux.HandleFunc("PUT /api/v1/tickets/{id}/claim", h.claimTicket)
	mux.HandleFunc("PUT /api/v1/tickets/{id}/owner", h.setTicketOwner)
	mux.HandleFunc("PUT /api/v1/tickets/{id}/status", h.changeTicketStatus)
	mux.HandleFunc("PUT /api/v1/tickets/{id}/subject", h.renameTicket)
	mux.HandleFunc("DELETE /api/v1/tickets/{id}/messages/{msgIdx}", h.deleteMessage)
	mux.HandleFunc("GET /api/v1/tickets/{id}/messages/{msgIdx}/attachments/{attIdx}", h.downloadAttachment)
	mux.HandleFunc("POST /api/v1/tickets/bulk", h.bulkTicketAction)
	mux.HandleFunc("POST /api/v1/tickets/merge", h.mergeTickets)

	// Users
	mux.HandleFunc("GET /api/v1/users", h.listUsers)
	mux.HandleFunc("POST /api/v1/users", h.createUser)
	mux.HandleFunc("GET /api/v1/users/{id}", h.getUser)
	mux.HandleFunc("PUT /api/v1/users/{id}", h.updateUser)
	mux.HandleFunc("DELETE /api/v1/users/{id}", h.deleteUser)

	// Mailboxes
	mux.HandleFunc("GET /api/v1/mailboxes", h.listMailboxesAPI)
	mux.HandleFunc("POST /api/v1/mailboxes", h.createMailbox)
	mux.HandleFunc("GET /api/v1/mailboxes/by-slug/{slug}", h.getMailboxBySlug)
	mux.HandleFunc("GET /api/v1/mailboxes/{id}", h.getMailboxAPI)
	mux.HandleFunc("PUT /api/v1/mailboxes/{id}", h.updateMailbox)
	mux.HandleFunc("DELETE /api/v1/mailboxes/{id}", h.deleteMailbox)
	mux.HandleFunc("POST /api/v1/mailboxes/{id}/fetch", h.fetchMailboxNow)
	mux.HandleFunc("POST /api/v1/mailboxes/list-imap-folders", h.listMailboxIMAPFolders)

	// Email (legacy/debug)
	mux.HandleFunc("GET /api/v1/email/status", h.emailStatus)
	mux.HandleFunc("POST /api/v1/email/reparse", h.reparseEmails)

	// Customer data (export and erase)
	mux.HandleFunc("GET /api/v1/customers", h.customerLookup)
	mux.HandleFunc("GET /api/v1/customers/export", h.customerExport)
	mux.HandleFunc("POST /api/v1/customers/erase", h.customerErase)

	// Maintenance
	mux.HandleFunc("POST /api/v1/attachments/cleanup", h.cleanupAttachments)

	// Settings
	mux.HandleFunc("GET /api/v1/settings", h.getSettings)
	mux.HandleFunc("GET /api/v1/settings/general/public", h.getPublicSettings)
	mux.HandleFunc("GET /api/v1/settings/auth/oidc-callback", h.getOIDCCallbackInfo)
	mux.HandleFunc("PUT /api/v1/settings/general", h.updateGeneralSettings)
	mux.HandleFunc("PUT /api/v1/settings/notifications", h.updateNotificationSettings)
	mux.HandleFunc("PUT /api/v1/settings/llm", h.updateLLMSettings)
	mux.HandleFunc("PUT /api/v1/settings/hupload", h.updateHuploadSettings)
	mux.HandleFunc("PUT /api/v1/settings/auth", h.updateAuthSettings)
	mux.HandleFunc("PUT /api/v1/settings/retention", h.updateRetentionSettings)

	// Dashboard
	mux.HandleFunc("GET /api/v1/stats", h.getStats)

	// Auth
	mux.HandleFunc("POST /api/v1/auth/login", h.login)
	mux.HandleFunc("GET /api/v1/auth/oidc/status", h.getOIDCLoginStatus)
	mux.HandleFunc("GET /api/v1/auth/oidc/start", h.oidcStart)
	mux.HandleFunc("GET /api/v1/auth/oidc/callback", h.oidcCallback)
	mux.HandleFunc("PUT /api/v1/auth/password", h.changePassword)
	mux.HandleFunc("PUT /api/v1/auth/avatar", h.updateAvatar)
	mux.HandleFunc("PUT /api/v1/auth/locale", h.updateLocale)
	mux.HandleFunc("PUT /api/v1/auth/pushover", h.updatePushoverKey)
	mux.HandleFunc("PUT /api/v1/auth/email-notifications", h.updateEmailNotifications)
	mux.HandleFunc("GET /api/v1/auth/me", h.getMe)

	// Passkeys
	mux.HandleFunc("GET /api/v1/auth/passkeys", h.listPasskeys)
	mux.HandleFunc("DELETE /api/v1/auth/passkeys/{id}", h.deletePasskey)
	mux.HandleFunc("POST /api/v1/auth/passkeys/register/begin", h.beginPasskeyRegistration)
	mux.HandleFunc("POST /api/v1/auth/passkeys/register/finish", h.finishPasskeyRegistration)
	mux.HandleFunc("POST /api/v1/auth/passkeys/login/begin", h.beginPasskeyLogin)
	mux.HandleFunc("POST /api/v1/auth/passkeys/login/finish", h.finishPasskeyLogin)

	// Health probes (unauthenticated)
	health := http.NewServeMux()
	health.HandleFunc("GET /livez", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("ok"))
	})
	health.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := db.Ping(ctx); err != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			w.Write([]byte("mongo: " + err.Error()))
			return
		}
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("ok"))
	})

	// Compose: health probes bypass auth, everything else goes through it
	top := http.NewServeMux()
	top.Handle("GET /livez", health)
	top.Handle("GET /readyz", health)
	top.Handle("/", authMiddleware(mux))

	return top
}

type handlers struct {
	db *store.DB
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]any{
		"error": map[string]string{
			"code":    code,
			"message": message,
		},
	})
}

func readJSON(r *http.Request, v any) error {
	defer r.Body.Close()
	return json.NewDecoder(r.Body).Decode(v)
}
