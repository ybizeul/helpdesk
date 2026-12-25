# Architecture

Helpdesk is a single Go program and a MongoDB database. The program serves the REST API and the web app, polls the mailboxes in the background, and sends the replies. There is no queue, no cache and no other service.

```text
                       ┌───────────────────────────────────────┐
  Browser  ── HTTP ──▶ │  helpdesk (one Go binary)             │ ◀─ OIDC ─▶ Identity provider
  (React app)          │                                       │
                       │  REST API  /api/v1                    │ ── REST ──▶ Hupload
                       │  Embedded web app  (everything else)  │
                       │  Background poller                    │ ── HTTPS ─▶ Pushover
                       └───────┬───────────────────┬───────────┘
                               │                   │
                            MongoDB        IMAP (read) / SMTP (send)
                                                   │
                                              Mail server
```

## Pieces

| Part | Where | What it does |
| --- | --- | --- |
| Entry point | `backend/cmd/helpdesk` | Reads the environment, connects to MongoDB, runs the start-up steps, starts the HTTP server and the poller. Sends `/api/*` to the API and everything else to the embedded web app. |
| API | `backend/internal/api` | Handlers on the standard library's `net/http` mux, with no framework. Routes are in `router.go`. Also holds sign-in, OIDC and WebAuthn. |
| Store | `backend/internal/store` | Every MongoDB operation, as methods on `*store.DB`: collections, indexes, counters, the start-up repairs, migrations and password hashing. |
| Models | `backend/internal/models` | The shared types, with `bson` and `json` tags. See [Data model](./data-model). |
| Email | `backend/internal/email` | IMAP fetching, MIME parsing, SMTP sending, saving to the Sent folder, moving to the Deleted folder. IMAP connections retry on temporary errors. |
| Notifications | `backend/internal/notify` | Pushover and email alerts, sent after a fetch brings new mail. |
| Hupload client | `backend/internal/hupload` | Creates shares and lists their files. |
| Web app | `frontend/` | React 19, Mantine, TipTap for the editor, Vite. Built once and embedded into the binary with `go:embed`. |

The web app uses hash routing (`/#/...`). The server never needs to know the routes of the app, and any path that is not a file returns the app's `index.html`.

## One process

A running Helpdesk is one process with four activities:

1. **Serving** HTTP: the API, and the files of the web app.
2. **Polling**: a loop that reads every enabled mailbox with an IMAP host, then waits for the shortest poll interval (60 seconds by default). Each fetch is limited to 2 minutes.
3. **Notifying**: after a fetch that created or updated cases, a goroutine sends Pushover and email notifications to the people who asked for them.
4. **Unparking**: once a day, a loop makes the parked cases whose period has passed `active` again.

Sign-in state that is not in the database lives in the memory of the process: OIDC sign-ins in progress, WebAuthn challenges and the login rate limit. That is why Helpdesk is meant to run as a [single instance](./guide/deployment#run-a-single-instance).

## Startup {#startup}

Before it listens, the server goes through these steps, in this order. A failure of any of them stops the start, except where noted.

1. **Connect** to MongoDB. It gives up after 10 seconds.
2. **Create the case number counter** at 999, if it does not exist, so that the first case is `#1000`.
3. **Number old cases** that have no number, oldest first.
4. **Fill in requester names** that are empty, from the `From` header of the first message.
5. **Repair text that is not valid UTF-8**, which MongoDB cannot index. It is done once, and recorded in the settings document. A failure is logged, and does not stop the start.
6. **Create the indexes**. The search index is built last, and a failure is logged without stopping the start.
7. **Make sure an admin exists**. On an empty database, it creates `admin@localhost` with `INIT_PASSWORD`, or with a random password that is not shown. When `INIT_PASSWORD` is set, it sets the password of the first admin.
8. **Run migrations**: rename the old status `open` to `active`, and, if there is no mailbox, create the **Default** mailbox from the old settings, and attach existing cases and users to it.
9. **One-time repairs**, each recorded in the settings document once done. A failure is logged, does not stop the start, and is retried at the next start:
   - give each attachment the `ticket_id` of the case that refers to it, when it has none or its case no longer exists. Downloads only serve files of the case they are asked from.
   - replace the guessable password that older versions gave to accounts created by single sign-on with a random one.

Stored emails are not parsed again at start. An admin can do it on demand with **Re-parse all emails** in **Settings**, **Tools**.

Then the HTTP server starts, and the poller. On `SIGINT` or `SIGTERM`, the poller stops, and the server finishes the requests in progress, for up to 10 seconds.

## How a message becomes a case

1. The poller connects to the mailbox over IMAP, with up to three tries for temporary errors, and lists the messages received since the last fetch plus any unread one.
2. Each message is parsed: sender, recipients, text and HTML bodies, inline images and attachments. The complete original is kept in the case.
3. A message that is already in a case, or has no `Message-ID`, is skipped.
4. The message is matched to a case by the four checks described in [How email becomes a case](./guide/email-to-case#which-case-does-a-message-belong-to), or opens a new case with the next number.
5. Attachments are saved in the `attachments` collection, and the message is marked as read on the server.
6. When a customer writes to a case, its status goes back to `unassigned`, or `active` if it has an owner, and it is marked unread.
7. The result lists the new and updated cases. If there are any, notifications go out.

## How a reply leaves

1. The web app sends the text and the HTML of the reply, and any attached files, to `POST /tickets/{id}/reply`.
2. The server stores the message in the case, sets the status to `waiting` and the owner to the sender, then answers `201`.
3. If the mailbox has an SMTP host, it builds the email with the subject `Re: [#1042] ...`, the threading headers `In-Reply-To`, `References`, `Thread-Topic` and `Thread-Index`, and a generated `Message-ID`. Attached files become MIME attachments, and are read back from the `attachments` collection when a message is sent again. It sends it, and stores the `Message-ID` on the message.
4. If sending fails, the error is stored on the message as `send_error`. The web app shows it, with a retry button.
5. A copy of the sent email is appended to the Sent folder of the mailbox, if one is set.

## Authentication

- **Password**: Argon2id hashes. The server answers a sign-in with a JWT signed with HMAC-SHA256 and `JWT_SECRET`, valid for 24 hours, with the user id, name and role.
- **OIDC**: authorization code flow. The server fetches the provider's discovery document, redirects, then checks the ID token, creates or updates the account and issues the same JWT. The token is given back to the web app in the fragment of the redirect address.
- **Passkeys**: WebAuthn with discoverable credentials. The server keeps the public keys.
- Every request except sign-in carries the token in the `Authorization` header. A middleware checks it, and handlers check the role and the mailbox access.

See [Sign-in, OIDC and passkeys](./guide/authentication).

## Access control

Two roles exist, `admin` and `agent` (shown as **User**). Admins can do everything. A **User** only sees cases of the mailboxes in their account: the list, the dashboard, searches, merges and bulk actions are all limited to them. The role comes from the token, and the mailboxes are read from the database at each request.

## Building and releasing

The frontend is built into `backend/cmd/helpdesk/dist`, and compiled into the binary by `go:embed`. GoReleaser builds the binaries for Linux, macOS and Windows on `amd64` and `arm64`, and a `linux/amd64` container image. See [Development](./development#releases).
