package models

import (
	"time"
)

type TicketStatus string

const (
	TicketStatusUnassigned TicketStatus = "unassigned"
	TicketStatusActive     TicketStatus = "active"
	TicketStatusWaiting    TicketStatus = "waiting"
	TicketStatusClosed     TicketStatus = "closed"
	TicketStatusParked     TicketStatus = "parked"
)

type TicketPriority string

const (
	PriorityLow    TicketPriority = "low"
	PriorityNormal TicketPriority = "normal"
	PriorityHigh   TicketPriority = "high"
	PriorityUrgent TicketPriority = "urgent"
)

type UserRole string

const (
	RoleAdmin UserRole = "admin"
	RoleAgent UserRole = "agent"
)

type Requester struct {
	Name  string `bson:"name" json:"name"`
	Email string `bson:"email" json:"email"`
}

type MessageAttachment struct {
	AttachmentID string `bson:"attachment_id,omitempty" json:"attachment_id,omitempty"`
	Filename     string `bson:"filename" json:"filename"`
	ContentType  string `bson:"content_type" json:"content_type"`
	Size         int    `bson:"size" json:"size"`
	Data         []byte `bson:"data" json:"-"`
}

type Message struct {
	MessageID   string              `bson:"message_id,omitempty" json:"message_id,omitempty"`
	From        string              `bson:"from" json:"from"`
	To          []string            `bson:"to,omitempty" json:"to,omitempty"`
	Subject     string              `bson:"subject,omitempty" json:"subject,omitempty"`
	Cc          []string            `bson:"cc,omitempty" json:"cc,omitempty"`
	Body        string              `bson:"body" json:"body"`
	HTML        string              `bson:"html,omitempty" json:"html,omitempty"`
	RawEmail    []byte              `bson:"raw_email,omitempty" json:"-"`
	Attachments []MessageAttachment `bson:"attachments,omitempty" json:"attachments,omitempty"`
	SendError   string              `bson:"send_error,omitempty" json:"send_error,omitempty"`
	Private     bool                `bson:"private,omitempty" json:"private,omitempty"`
	CreatedAt   time.Time           `bson:"created_at" json:"created_at"`
}

type Ticket struct {
	ID            string         `bson:"_id,omitempty" json:"id"`
	Number        int            `bson:"number" json:"number"`
	MailboxID     string         `bson:"mailbox_id,omitempty" json:"mailbox_id,omitempty"`
	HuploadShare  string         `bson:"hupload_share,omitempty" json:"hupload_share,omitempty"`
	HuploadURL    string         `bson:"hupload_url,omitempty" json:"hupload_url,omitempty"`
	Subject       string         `bson:"subject" json:"subject"`
	Status        TicketStatus   `bson:"status" json:"status"`
	Priority      TicketPriority `bson:"priority" json:"priority"`
	AssigneeID    string         `bson:"assignee_id,omitempty" json:"assignee_id,omitempty"`
	OwnerID       string         `bson:"owner_id,omitempty" json:"owner_id,omitempty"`
	Requester     Requester      `bson:"requester" json:"requester"`
	Messages      []Message      `bson:"messages" json:"messages"`
	Tags          []string       `bson:"tags,omitempty" json:"tags,omitempty"`
	EmailThreadID string         `bson:"email_thread_id,omitempty" json:"email_thread_id,omitempty"`
	ThreadTopic   string         `bson:"thread_topic,omitempty" json:"thread_topic,omitempty"`
	ThreadIndex   string         `bson:"thread_index,omitempty" json:"thread_index,omitempty"`
	Unread        bool           `bson:"unread" json:"unread"`
	CreatedAt     time.Time      `bson:"created_at" json:"created_at"`
	UpdatedAt     time.Time      `bson:"updated_at" json:"updated_at"`
	ClosedAt      *time.Time     `bson:"closed_at,omitempty" json:"closed_at,omitempty"`
	// ParkedUntil and ParkedDays are set only while the case is parked. Cases
	// parked before the period existed have neither, and stay parked.
	ParkedUntil *time.Time `bson:"parked_until,omitempty" json:"parked_until,omitempty"`
	ParkedDays  int        `bson:"parked_days,omitempty" json:"parked_days,omitempty"`
	// ErasedAt is set when the customer's data was removed from the case but
	// the case itself was kept for statistics.
	ErasedAt *time.Time `bson:"erased_at,omitempty" json:"erased_at,omitempty"`
}

// AuditEntry records an export or an erasure of a customer's data. It holds no
// content: the customer is identified by a hash of the email address only.
type AuditEntry struct {
	ID           string    `bson:"_id,omitempty" json:"id"`
	At           time.Time `bson:"at" json:"at"`
	ActorID      string    `bson:"actor_id" json:"actor_id"`
	ActorName    string    `bson:"actor_name" json:"actor_name"`
	Action       string    `bson:"action" json:"action"`
	Mode         string    `bson:"mode,omitempty" json:"mode,omitempty"`
	SubjectHash  string    `bson:"subject_hash" json:"subject_hash"`
	Cases        int       `bson:"cases" json:"cases"`
	Messages     int       `bson:"messages" json:"messages"`
	Attachments  int       `bson:"attachments" json:"attachments"`
	MailPurged   int       `bson:"mail_purged,omitempty" json:"mail_purged,omitempty"`
	SkippedCases int       `bson:"skipped_cases,omitempty" json:"skipped_cases,omitempty"`
	Failed       int       `bson:"failed,omitempty" json:"failed,omitempty"`
}

type User struct {
	ID                        string    `bson:"_id,omitempty" json:"id"`
	Name                      string    `bson:"name" json:"name"`
	Email                     string    `bson:"email" json:"email"`
	Role                      UserRole  `bson:"role" json:"role"`
	Locale                    string    `bson:"locale,omitempty" json:"locale,omitempty"`
	Avatar                    string    `bson:"avatar,omitempty" json:"avatar,omitempty"`
	PushoverKey               string    `bson:"pushover_key,omitempty" json:"pushover_key,omitempty"`
	EmailNotifyNewCases       bool      `bson:"email_notify_new_cases,omitempty" json:"email_notify_new_cases,omitempty"`
	EmailNotifyReplyToMyCases bool      `bson:"email_notify_reply_to_my_cases,omitempty" json:"email_notify_reply_to_my_cases,omitempty"`
	EmailNotifyAnyEmail       bool      `bson:"email_notify_any_email,omitempty" json:"email_notify_any_email,omitempty"`
	PasswordHash              string    `bson:"password_hash" json:"-"`
	Mailboxes                 []string  `bson:"mailboxes,omitempty" json:"mailboxes,omitempty"`
	CreatedAt                 time.Time `bson:"created_at" json:"created_at"`
}

type Attachment struct {
	ID          string    `bson:"_id,omitempty" json:"id"`
	TicketID    string    `bson:"ticket_id" json:"ticket_id"`
	MessageID   string    `bson:"message_id,omitempty" json:"message_id,omitempty"`
	Filename    string    `bson:"filename" json:"filename"`
	ContentType string    `bson:"content_type" json:"content_type"`
	Size        int64     `bson:"size" json:"size"`
	Data        []byte    `bson:"data,omitempty" json:"-"`
	StoragePath string    `bson:"storage_path" json:"-"`
	CreatedAt   time.Time `bson:"created_at" json:"created_at"`
}

type PasskeyCredential struct {
	ID              string    `bson:"_id,omitempty" json:"id"`
	UserID          string    `bson:"user_id" json:"user_id"`
	Name            string    `bson:"name" json:"name"`
	CredentialID    []byte    `bson:"credential_id" json:"-"`
	PublicKey       []byte    `bson:"public_key" json:"-"`
	AttestationType string    `bson:"attestation_type" json:"-"`
	Transports      []string  `bson:"transports,omitempty" json:"-"`
	BackupEligible  bool      `bson:"backup_eligible" json:"-"`
	BackupState     bool      `bson:"backup_state" json:"-"`
	AAGUID          []byte    `bson:"aaguid" json:"-"`
	SignCount       uint32    `bson:"sign_count" json:"-"`
	CloneWarning    bool      `bson:"clone_warning" json:"-"`
	CreatedAt       time.Time `bson:"created_at" json:"created_at"`
}

type EmailSettings struct {
	IMAPHost            string `bson:"imap_host" json:"imap_host"`
	IMAPPort            int    `bson:"imap_port" json:"imap_port"`
	IMAPTLS             bool   `bson:"imap_tls" json:"imap_tls"`
	IMAPUser            string `bson:"imap_user" json:"imap_user"`
	IMAPPassword        string `bson:"imap_password" json:"imap_password"`
	IMAPMailbox         string `bson:"imap_mailbox" json:"imap_mailbox"`
	SentMailbox         string `bson:"sent_mailbox,omitempty" json:"sent_mailbox,omitempty"`
	SMTPHost            string `bson:"smtp_host" json:"smtp_host"`
	SMTPPort            int    `bson:"smtp_port" json:"smtp_port"`
	SMTPTLS             bool   `bson:"smtp_tls" json:"smtp_tls"`
	SMTPUser            string `bson:"smtp_user" json:"smtp_user"`
	SMTPPassword        string `bson:"smtp_password" json:"smtp_password"`
	SMTPFrom            string `bson:"smtp_from" json:"smtp_from"`
	DeletedMailbox      string `bson:"deleted_mailbox,omitempty" json:"deleted_mailbox,omitempty"`
	PollIntervalSeconds int    `bson:"poll_interval_seconds" json:"poll_interval_seconds"`
}

type LLMSettings struct {
	Endpoint string `bson:"endpoint" json:"endpoint"`
	APIKey   string `bson:"api_key" json:"api_key"`
	Model    string `bson:"model" json:"model"`
	Enabled  bool   `bson:"enabled" json:"enabled"`
}

type HuploadSettings struct {
	WebsiteURL   string `bson:"website_url,omitempty" json:"website_url,omitempty"`
	APIKey       string `bson:"api_key,omitempty" json:"api_key,omitempty"`
	ShareMessage string `bson:"share_message,omitempty" json:"share_message,omitempty"`
}

type AuthSettings struct {
	OIDCEnabled       bool              `bson:"oidc_enabled" json:"oidc_enabled"`
	DisableLocalLogin bool              `bson:"disable_local_login" json:"disable_local_login"`
	OIDCIssuer        string            `bson:"oidc_issuer,omitempty" json:"oidc_issuer,omitempty"`
	OIDCClientID      string            `bson:"oidc_client_id,omitempty" json:"oidc_client_id,omitempty"`
	OIDCClientSecret  string            `bson:"oidc_client_secret,omitempty" json:"oidc_client_secret,omitempty"`
	OIDCAdminGroup    string            `bson:"oidc_admin_group,omitempty" json:"oidc_admin_group,omitempty"`
	GroupRoleMappings map[string]string `bson:"group_role_mappings,omitempty" json:"group_role_mappings,omitempty"`
}

type RetentionSettings struct {
	Enabled bool `bson:"enabled" json:"enabled"`
	Days    int  `bson:"days" json:"days"`
}

type Settings struct {
	ID               string            `bson:"_id" json:"id"`
	SiteName         string            `bson:"site_name,omitempty" json:"site_name,omitempty"`
	WebsiteURL       string            `bson:"website_url,omitempty" json:"website_url,omitempty"`
	PushoverAppToken string            `bson:"pushover_app_token,omitempty" json:"pushover_app_token,omitempty"`
	LLM              LLMSettings       `bson:"llm" json:"llm"`
	Hupload          HuploadSettings   `bson:"hupload" json:"hupload"`
	Auth             AuthSettings      `bson:"auth" json:"auth"`
	Retention        RetentionSettings `bson:"retention" json:"retention"`
	UpdatedAt        time.Time         `bson:"updated_at" json:"updated_at"`
}

type Mailbox struct {
	ID            string        `bson:"_id,omitempty" json:"id"`
	Name          string        `bson:"name" json:"name"`
	Slug          string        `bson:"slug" json:"slug"`
	Enabled       bool          `bson:"enabled" json:"enabled"`
	Email         EmailSettings `bson:"email" json:"email"`
	Signature     string        `bson:"signature,omitempty" json:"signature,omitempty"`
	OIDCGroup     string        `bson:"oidc_group,omitempty" json:"oidc_group,omitempty"`
	LastFetchedAt *time.Time    `bson:"last_fetched_at,omitempty" json:"last_fetched_at,omitempty"`
	CreatedAt     time.Time     `bson:"created_at" json:"created_at"`
	UpdatedAt     time.Time     `bson:"updated_at" json:"updated_at"`
}
