# Data model

Helpdesk stores everything in one MongoDB database (`helpdesk` by default, see `MONGO_DB`). There are eight collections. Dates are stored as BSON dates, and ids as `ObjectId` in `_id`, shown as hex strings in the API.

| Collection | One document per |
| --- | --- |
| [`tickets`](#tickets) | Case, with all its messages inside. |
| [`attachments`](#attachments) | File attached to a received message. |
| [`users`](#users) | Account. |
| [`passkeys`](#passkeys) | Registered passkey. |
| [`mailboxes`](#mailboxes) | Mailbox. |
| [`settings`](#settings) | Nothing: there is a single document, `_id: "global"`. |
| [`counters`](#counters) | Sequence. There is one, `ticket_number`. |
| [`audit_log`](#audit-log) | Export or erasure of a customer's data. |

The code calls a case a *ticket*, and a regular user an *agent*. The web app calls them *case* and *User*.

## tickets

| Field | Type | Notes |
| --- | --- | --- |
| `number` | int | The number people see, `#1042`. Unique. From the `ticket_number` counter, starting at 1000. |
| `mailbox_id` | string | Id of the mailbox. |
| `subject` | string | |
| `status` | string | `unassigned`, `active`, `waiting`, `closed` or `parked`. |
| `priority` | string | `low`, `normal`, `high` or `urgent`. Cases created from email get `normal`. |
| `requester` | object | `name` and `email`. |
| `owner_id` | string | Id of the user who owns the case. Missing when nobody does. |
| `assignee_id` | string | Older field, still stored and filterable. The web app does not use it. |
| `unread` | bool | |
| `tags` | array of string | Searchable. The web app has no tag editor. |
| `messages` | array | See below. |
| `email_thread_id` | string | `Message-ID` of the email that opened the case. |
| `thread_topic`, `thread_index` | string | Outlook threading headers. |
| `hupload_share`, `hupload_url` | string | The case's upload share. See [Hupload](./guide/hupload). |
| `closed_at` | date | Set when the case becomes `closed`, and cleared when it stops being closed. Used by [case retention](./guide/retention). Missing on cases that are not closed. |
| `parked_until`, `parked_days` | date, int | When a parked case becomes active again, and the number of days that was chosen. Missing on cases that are not parked, and on cases parked before the period existed. |
| `erased_at` | date | Set when the customer's data was erased but the case was kept. See [Customer data](./guide/customer-data). |
| `created_at`, `updated_at` | date | |

Each entry of `messages`:

| Field | Type | Notes |
| --- | --- | --- |
| `message_id` | string | The `Message-ID` header. For a reply, the id Helpdesk generated. Used to avoid importing a message twice. |
| `from` | string | Sender. For a private note, the id of the user who wrote it, or `system` for a note added by Helpdesk. |
| `to`, `cc` | array of string | |
| `subject` | string | |
| `body`, `html` | string | Plain-text and HTML versions. |
| `raw_email` | binary | The complete original email, kept so that messages can be parsed again. Not sent by the API. |
| `attachments` | array | `attachment_id` (id in the `attachments` collection), `filename`, `content_type` and `size`. |
| `private` | bool | `true` for a private note. |
| `send_error` | string | The error of a reply that could not be sent. |
| `created_at` | date | When the email was sent, or when the reply was written. |

### Indexes

| Fields | Kind |
| --- | --- |
| `number` | Unique, sparse. |
| `status`, `updated_at` (descending) | |
| `status`, `closed_at` (ascending) | Used by case retention. |
| `status`, `parked_until` (ascending) | Used to bring parked cases back. |
| `assignee_id`, `email_thread_id`, `requester.email`, `mailbox_id` | One index each. |
| `subject`, `requester.name`, `requester.email`, `tags`, `messages.body` | Text index `tickets_text`, no language (so no stemming), with weights 10, 5, 8, 4 and 1. This is what [word search](./guide/search) uses. |

The text index is built at start-up on a best-effort basis. If it cannot be built, Helpdesk logs the error and keeps running without word search.

## attachments

| Field | Notes |
| --- | --- |
| `ticket_id`, `message_id` | The case, and the `Message-ID` of the message. Downloads, re-sends and exports only use a file whose `ticket_id` is the case it is reached from. |
| `filename`, `content_type`, `size` | |
| `data` | The file, as binary. |
| `created_at` | |

Index on `ticket_id`.

Deleting a case does not remove its attachment documents.

## users

| Field | Notes |
| --- | --- |
| `name`, `email` | `email` is unique and is the sign-in name. |
| `role` | `admin` or `agent`. |
| `password_hash` | Argon2id. Never returned by the API. |
| `mailboxes` | Array of mailbox ids a user with the `agent` role can see. Admins see all. |
| `avatar` | A small image as a data URL, under 100 KB. |
| `locale` | Date and time locale, such as `fr-FR`. |
| `pushover_key` | The user's Pushover key. |
| `email_notify_new_cases`, `email_notify_reply_to_my_cases`, `email_notify_any_email` | Email alerts. |
| `created_at` | |

## passkeys

| Field | Notes |
| --- | --- |
| `user_id` | The owner. |
| `name` | The label chosen at registration. |
| `credential_id` | Unique. |
| `public_key`, `attestation_type`, `transports`, `aaguid` | WebAuthn registration data. |
| `backup_eligible`, `backup_state`, `sign_count`, `clone_warning` | WebAuthn state, updated at each sign-in. |
| `created_at` | |

Index on `user_id`. Private keys never reach Helpdesk.

## mailboxes

| Field | Notes |
| --- | --- |
| `name`, `slug` | `slug` is unique. |
| `enabled` | When `false`, the mailbox is not polled. |
| `email` | Connection settings: IMAP, SMTP, folders, poll interval. See the [API](./api#mailboxes) for the fields. Passwords are stored as typed. |
| `signature` | HTML. |
| `oidc_group` | Group name that grants access. |
| `last_fetched_at` | When mail was last fetched successfully. |
| `created_at`, `updated_at` | |

## settings

A single document, `_id: "global"`.

| Field | Notes |
| --- | --- |
| `site_name`, `website_url` | General settings. |
| `pushover_app_token` | |
| `hupload` | `website_url`, `api_key`, `share_message`. |
| `auth` | `oidc_enabled`, `disable_local_login`, `oidc_issuer`, `oidc_client_id`, `oidc_client_secret`, `oidc_admin_group`. |
| `retention` | `enabled` and `days`. See [Case retention](./guide/retention). |
| `llm` | Reserved. Not used by the web app. |
| `ticket_utf8_sanitized_at` | Set once the start-up text repair has finished. |
| `updated_at` | |

## counters

`{ _id: "ticket_number", seq: 1042 }`. The last number given out. It is created with `seq: 999`, so the first case is `#1000`, and each new case increments it atomically. Numbers are never reused, so deleting or merging cases leaves gaps.

## audit_log

One document each time an admin [exports or erases a customer's data](./guide/customer-data). It holds no content and no email address.

| Field | Notes |
| --- | --- |
| `at` | When it happened. Indexed. |
| `actor_id`, `actor_name` | The admin who did it. |
| `action` | `customer_export` or `customer_erase`. |
| `mode` | For an erasure, `delete` or `anonymize`. |
| `subject_hash` | SHA-256 of the lower-case email address. Lets you show that a request was handled, by hashing the address again. |
| `cases`, `messages`, `attachments` | How many were exported or erased. |
| `mail_purged` | Emails deleted from the mail server, when the erasure asked for it. |
| `skipped_cases` | Cases that only mention the address and were not erased. |
| `failed` | Cases that could not be anonymized. |

## Changes at start-up

Helpdesk adjusts old data when it starts. See [Architecture](./architecture#startup).

- `open` becomes `active` for old cases.
- Instances from before mailboxes existed get a **Default** mailbox, holding the old email settings, and every case and user is attached to it.
- Cases without a number get one, in order of creation.
