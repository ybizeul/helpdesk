# API reference

The web app is a client of the REST API, and anything it does, a script can do. All routes live under `/api/v1`, speak JSON, and are served by the same process and port as the web app.

::: info Not a stable public API
The API is built for the web app and changes with it. Check this page against the version you run, and prefer pinning a [release tag](./guide/installation#choosing-a-version) if you script against it.
:::

## Authentication

Sign in to get a token, then send it with each request:

```sh
TOKEN=$(curl -s https://helpdesk.example.com/api/v1/auth/login \
  -H 'Content-Type: application/json' \
  -d '{"email":"admin@localhost","password":"change-me"}' | jq -r .token)

curl -s https://helpdesk.example.com/api/v1/tickets \
  -H "Authorization: Bearer $TOKEN"
```

- The token is a JWT signed with `HS256` and `JWT_SECRET`, valid for **24 hours**. It carries the user's id (`sub`), name, and role.
- Only these routes work without a token: `POST /auth/login`, `GET /auth/oidc/status`, `GET /auth/oidc/start`, `GET /auth/oidc/callback`, the two `passkeys/login` routes, and `GET /settings/general/public`.
- Attachment downloads also accept the token in a `?token=` query parameter, so that a link or an `<img>` can use it.
- A missing, bad or expired token gives `401 UNAUTHORIZED`.

Routes marked **admin** answer `403 FORBIDDEN` (`admin role required`) to anyone else. Routes that concern a case also check that the caller can access the case's mailbox, and answer `403 FORBIDDEN` if not. Admins can access every mailbox.

## Errors

Every error has the same shape, with an HTTP status that matches:

```json
{ "error": { "code": "TICKET_NOT_FOUND", "message": "ticket not found" } }
```

Success responses are JSON, or `204 No Content` when there is nothing to return.

| Status | Codes |
| --- | --- |
| `400` | `INVALID_JSON`, `INVALID_ID`, `INVALID_INDEX`, `INVALID_OWNER`, `INVALID_ACTION`, `INVALID_SLUG`, `MISSING_FIELDS`, `MISSING_STATUS`, `INVALID_PARK_DAYS`, `NO_IDS`, `TOO_FEW`, `NOT_FOUND`, `SUBJECT_REQUIRED`, `NAME_REQUIRED`, `PASSWORD_TOO_SHORT`, `AVATAR_TOO_LARGE`, `NO_EMAIL_CONFIG`, `SMTP_NOT_CONFIGURED`, `HUPLOAD_NOT_CONFIGURED`, `HUPLOAD_INVALID_CONFIG` |
| `401` | `UNAUTHORIZED`, `INVALID_CREDENTIALS` |
| `403` | `FORBIDDEN`, `WRONG_PASSWORD`, `LOCAL_LOGIN_DISABLED`, `LAST_ADMIN` |
| `404` | `TICKET_NOT_FOUND`, `USER_NOT_FOUND`, `MAILBOX_NOT_FOUND`, `ATTACHMENT_NOT_FOUND` |
| `409` | `USER_EXISTS`, `SLUG_TAKEN`, `MAILBOX_HAS_TICKETS` |
| `410` | `MOVED` (old per-instance email and signature settings, now per mailbox) |
| `429` | `RATE_LIMITED` |
| `502` | `IMAP_ERROR`, `SEND_FAILED`, `HUPLOAD_CREATE_FAILED`, `HUPLOAD_LIST_FAILED` |
| `500` | `DB_ERROR`, `TOKEN_ERROR` |

## Cases

In the API, a case is a **ticket**. Statuses are `unassigned`, `active`, `waiting`, `closed` and `parked`. Priorities are `low`, `normal`, `high` and `urgent`.

| Route | Description |
| --- | --- |
| `GET /tickets` | List cases. See the query parameters below. |
| `POST /tickets` | Create a case from `subject` (required), `mailbox_id`, `requester`, `priority` (default `normal`) and `tags`. Other fields, messages included, are ignored: send the first message with `POST /tickets/{id}/reply`. Returns `201` with the case. |
| `GET /tickets/{id}` | One case, with its messages. Marks it as read. `{id}` is the case id, **or the case number**, for example `/tickets/1042`. |
| `PUT /tickets/{id}` | Change `subject`, `status` (with `park_days` for `parked`), `priority`, `tags` or `requester`. Other fields are ignored. `400 INVALID_UPDATE` for an empty subject, an unknown status or priority, or `parked` without a valid `park_days`. |
| `DELETE /tickets/{id}` | **Admin.** Delete the case and move its source emails to the Deleted folder. |
| `POST /tickets/{id}/reply` | Reply to the requester. |
| `POST /tickets/{id}/note` | Add a private note. |
| `POST /tickets/{id}/retry-send` | Send a reply again. |
| `PUT /tickets/{id}/status` | Set the status. |
| `PUT /tickets/{id}/subject` | Rename the case. |
| `PUT /tickets/{id}/claim` | Take the case for the caller. |
| `PUT /tickets/{id}/owner` | **Admin.** Set the owner. |
| `PUT /tickets/{id}/assign` | Set `assignee_id`. Kept for old clients: the web app uses the owner. |
| `DELETE /tickets/{id}/messages/{index}` | Delete a message. `index` starts at 0. |
| `GET /tickets/{id}/messages/{index}/attachments/{n}` | Download an attachment. |
| `POST /tickets/bulk` | Act on several cases. |
| `POST /tickets/merge` | Merge cases into the one with the lowest number. |
| `POST /tickets/{id}/hupload/share` | Create, or get, the case's upload share. |
| `GET /tickets/{id}/hupload/items` | List the files uploaded to the share. |

### List cases

`GET /tickets` returns an array of cases without their messages, but with a `message_count`.

| Parameter | Meaning |
| --- | --- |
| `mailbox_id` | Only this mailbox. Without it, an admin gets every mailbox, and anyone else gets their own mailboxes. `403` if the caller cannot access it. |
| `status` | Only this status. |
| `include_closed` | Any value: include `closed` and `parked` cases. By default, they are left out when neither `status` nor `q` is given. |
| `assignee_id` | Only cases with this `assignee_id`. |
| `q` | Search text. A number or `#number` finds a case, text with `@` finds requester addresses, anything else is a phrase search. At most 50 cases come back. See [Searching](./guide/search). |

Without `q`, cases are sorted by status (`unassigned`, `active`, `waiting`, `closed`, `parked`), then unread first, then most recently updated first.

### Create a case

```json
{
  "mailbox_id": "665f...",
  "subject": "Printer is on fire",
  "requester": { "name": "Alice", "email": "alice@example.com" },
  "priority": "high",
  "messages": []
}
```

`subject` is required. The status is always `unassigned` and the number comes from the shared sequence. Without `messages`, the first reply is sent as a new conversation.

### Reply

```json
{ "body": "Plain text version", "html": "<p>HTML version</p>" }
```

To attach files, send `multipart/form-data` instead: the JSON above in a `message` field, and each file in a repeated `files` field. Limits: 10 files, 10 MB each, 20 MB in total (`413 ATTACHMENT_TOO_LARGE` or `ATTACHMENTS_TOO_LARGE`, or `400 TOO_MANY_ATTACHMENTS`). The files are stored in the `attachments` collection and listed in the message's `attachments`, and the email is sent as `multipart/mixed`. An `attachments` list in the JSON itself is ignored.

The message is added to the case, the status becomes `waiting`, and the caller becomes the owner. If the mailbox has an SMTP host, the email is sent at once. Returns `201` with the message. A refusal from the SMTP server does not fail the call: the message is kept, and its `send_error` field holds the reason. Use `retry-send` with `{"message_index": 3}` to try again. It returns `{"status":"sent"}`, or `502 SEND_FAILED`.

### Notes, status, owner

| Route | Body |
| --- | --- |
| `POST /tickets/{id}/note` | `{"body": "...", "html": "..."}` |
| `PUT /tickets/{id}/status` | `{"status": "closed"}`, or `{"status": "parked", "park_days": 7}`. `park_days` is required to park a case: a whole number from 1 to 3650, or `400 INVALID_PARK_DAYS`. |
| `PUT /tickets/{id}/subject` | `{"subject": "New subject"}` |
| `PUT /tickets/{id}/owner` | `{"owner_id": "<user id>"}`. The user must be an admin or have access to the case's mailbox, or `400 INVALID_OWNER`. |

Setting an owner, or claiming, moves an `unassigned` case to `active`. See [Owners, statuses and merging](./guide/ownership).

### Bulk actions

```json
{ "ids": ["665f...", "665g..."], "action": "set_status", "status": "closed" }
```

| `action` | Effect | Response |
| --- | --- | --- |
| `mark_read`, `mark_unread` | Change the unread flag. | `{"updated": 2}` |
| `set_status` | Needs `status`, and `park_days` when the status is `parked`. | `{"updated": 2}` |
| `delete` | **Admin.** | `{"deleted": 2}` |

Cases in mailboxes the caller cannot access are silently left out.

### Merge

```json
{ "ids": ["665f...", "665g..."] }
```

At least two cases are needed. The messages of all of them go to the case with the **lowest number**, in date order, and the subject is taken from the case that holds the most recent message. The others are deleted. Returns `{"merged_into": "<id>", "ticket_number": 1042}`.

### Hupload

`POST /tickets/{id}/hupload/share` returns `{"share": "...", "share_url": "...", "reused": false}`, with `201` for a new share and `200` when the case already had one. `GET /tickets/{id}/hupload/items` returns the same fields plus `items`, each with `filename`, `size`, `uploaded_at` and `download_url`. See [Hupload](./guide/hupload).

## Dashboard

| Route | Description |
| --- | --- |
| `GET /stats` | Counts of cases for the caller's mailboxes: `total`, `unassigned`, `active`, `waiting`, `closed`, `parked`. |

## Users

All routes are **admin** only.

| Route | Description |
| --- | --- |
| `GET /users` | List users. Password hashes are never returned. |
| `POST /users` | Create a user. Body: `name`, `email`, `role` (`admin` or `agent`), `password`. `email` and `password` are required. `409 USER_EXISTS` for a known email. Mailboxes are not taken here: use `PUT`. |
| `GET /users/{id}` | One user. |
| `PUT /users/{id}` | Change fields: `name`, `email`, `role`, `mailboxes` (array of mailbox ids), and `password` to set a new one. |
| `DELETE /users/{id}` | Delete a user. The cases they owned lose their owner. `403 LAST_ADMIN` for the last admin. |

## Mailboxes

| Route | Description |
| --- | --- |
| `GET /mailboxes` | The mailboxes the caller can access, each with an `unread_count`. For non-admins, the `email` object (credentials) is emptied. |
| `GET /mailboxes/{id}` | One mailbox. |
| `GET /mailboxes/by-slug/{slug}` | One mailbox, by its slug. |
| `POST /mailboxes` | **Admin.** Create. Body: `{"name": "Support"}`. The slug comes from the name. |
| `PUT /mailboxes/{id}` | **Admin.** Change `name`, `slug`, `enabled`, `signature`, `oidc_group` and `email`. Other fields are ignored. |
| `DELETE /mailboxes/{id}` | **Admin.** `409 MAILBOX_HAS_TICKETS` while cases remain. |
| `POST /mailboxes/{id}/fetch` | **Admin.** Fetch now. Returns `{"created": 1, "updated": 0, "count": 1}`, or `502 IMAP_ERROR`. |
| `POST /mailboxes/list-imap-folders` | **Admin.** Body: the `email` settings. Returns the folders of the account. |

The `email` object has `imap_host`, `imap_port`, `imap_tls`, `imap_user`, `imap_password`, `imap_mailbox`, `sent_mailbox`, `deleted_mailbox`, `smtp_host`, `smtp_port`, `smtp_tls`, `smtp_user`, `smtp_password`, `smtp_from` and `poll_interval_seconds`.

## Settings

| Route | Description |
| --- | --- |
| `GET /settings/general/public` | No sign-in. `{"site_name": "...", "hupload_enabled": true}`. |
| `GET /settings` | **Admin.** All global settings, including secrets, and `debug`. |
| `PUT /settings/general` | **Admin.** `{"site_name": "...", "website_url": "..."}`. |
| `PUT /settings/notifications` | **Admin.** `{"pushover_app_token": "..."}`. Empty removes it. |
| `PUT /settings/hupload` | **Admin.** `{"website_url", "api_key", "share_message"}`. |
| `PUT /settings/retention` | **Admin.** `{"enabled": true, "days": 90}`. `days` must be at least 1 when enabled, or `400 RETENTION_INVALID_DAYS`. See [Case retention](./guide/retention). |
| `PUT /settings/auth` | **Admin.** OIDC settings: `oidc_enabled`, `disable_local_login`, `oidc_issuer`, `oidc_client_id`, `oidc_client_secret`, `oidc_admin_group`. |
| `GET /settings/auth/oidc-callback` | **Admin.** `{"callback_endpoint": "..."}`, the redirect URI to register. |
| `PUT /settings/llm` | **Admin.** Stores LLM settings. Reserved: the web app does not use them yet. |

## Sign-in and profile

| Route | Description |
| --- | --- |
| `POST /auth/login` | Body: `email`, `password`. Returns `{"user": {...}, "token": "..."}`. `429` after too many failures. |
| `GET /auth/me` | The signed-in user. |
| `PUT /auth/password` | Body: `current_password`, `new_password` (8 characters at least). |
| `PUT /auth/avatar` | Body: `{"avatar": "<data URL>"}`, under 100 KB. |
| `PUT /auth/locale` | Body: `{"locale": "fr-FR"}`. |
| `PUT /auth/pushover` | Body: `{"pushover_key": "..."}`. |
| `PUT /auth/email-notifications` | Body: `email_notify_new_cases`, `email_notify_reply_to_my_cases`, `email_notify_any_email`. |

### OIDC

| Route | Description |
| --- | --- |
| `GET /auth/oidc/status` | `{"enabled": true, "disable_local_login": false}`. |
| `GET /auth/oidc/start?redirect=/` | Redirects to the provider. `redirect` must be a path inside the app. |
| `GET /auth/oidc/callback` | The redirect URI. On success, redirects to the app with the session token added to the address fragment. |

### Passkeys

| Route | Description |
| --- | --- |
| `GET /auth/passkeys` | The caller's passkeys. |
| `DELETE /auth/passkeys/{id}` | Remove one of the caller's passkeys. |
| `POST /auth/passkeys/register/begin` | Start a registration. Returns `session_id` and the WebAuthn `options`. |
| `POST /auth/passkeys/register/finish` | Body: `session_id`, `name`, `response`. |
| `POST /auth/passkeys/login/begin` | No sign-in. Returns `session_id` and `options`. |
| `POST /auth/passkeys/login/finish` | No sign-in. Body: `session_id`, `response`. Returns the same as `login`. |

## Customer data

All of these are **admin** only. They find a customer by email address, in the requester of a case and in the `From`, `To` and `Cc` of its messages. See [Customer data](./guide/customer-data) for what is covered.

| Route | Description |
| --- | --- |
| `GET /customers?email=alice@example.com` | The cases held about the address. Returns `requester` and `participant` totals (`cases`, `messages`, `attachments`), and `cases`: for each, `id`, `number`, `subject`, `status`, `role` (`requester` or `participant`), `messages`, `private_notes`, `attachments`. `400 INVALID_EMAIL` for an address that does not parse. |
| `GET /customers/export?email=alice@example.com` | A ZIP archive: `index.json`, and for each case a folder `cases/<number>/` with `case.json`, `emails/*.eml` (the original emails) and `attachments/*`. For a case the customer started, all messages; for a case that only mentions them, only the messages that name the address. Private notes are included, unless you add `include_private=false`. |
| `POST /customers/erase` | Erase the cases the customer started. Body: `email`, `mode` (`delete`, the default, or `anonymize`), `purge_mail` (`true` to also delete the emails from the IMAP inbox, Deleted and Sent folders, before anything else; `false`, the default, only moves them to the Deleted folder) and `dry_run` (`true` to count only). Returns `cases`, `messages`, `attachments`, `deleted`, `anonymized`, `failed`, `mail_messages`, `mail_purged`, `mail_skipped` (mailboxes without IMAP settings) and `not_erased`, the cases that only mention the address and were left alone. With `purge_mail`, `502 MAIL_PURGE_FAILED` means the mail server could not be cleaned and nothing was erased: repeat the call once fixed. |

`mail_purged` is the number of messages removed, which can be higher than the number of emails received, since replies are also deleted from the Sent folder. Every export and every erasure adds an entry to the [`audit_log`](./data-model#audit-log).

## Maintenance

| Route | Description |
| --- | --- |
| `GET /email/status` | Always `{"status": "not_configured"}`. Kept for old clients. |
| `POST /email/reparse` | **Admin.** Re-read the stored original emails of all cases and rebuild their text, HTML and attachments. Returns `{"updated": 3}`, the number of cases changed. |
| `POST /attachments/cleanup` | **Admin.** Delete the files in the `attachments` collection that no message refers to, such as the files left by cases deleted in older versions. Files less than an hour old are skipped. With `?dry_run=true` nothing is deleted. Returns `{"orphans": 4, "bytes": 81920, "deleted": 4, "dry_run": false}`. |

The two health routes, `/livez` and `/readyz`, are not part of the API in the single binary. See [Health checks](./guide/deployment#health).
