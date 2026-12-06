# Introduction

Helpdesk is an email-first customer support platform.

It is built for teams that already receive support requests by email and want better visibility, ownership and response workflows, without asking customers to use a portal or create an account. Customers write to your support address and read your answers in their own mail client. Behind the scenes, your team works in a shared web app.

![The case list, with the selected case open below it](../screenshots/03-acme-ticket-detail.png)

## How it works

1. **Connect a mailbox.** An admin gives Helpdesk the IMAP and SMTP details of a support address. See [Mailboxes](./mailboxes).
2. **Mail becomes cases.** Helpdesk polls the inbox. Each new conversation opens a numbered case, and later messages in the same conversation are added to it. See [How email becomes a case](./email-to-case).
3. **The team works the case.** Someone claims it, replies from the web app, adds private notes, and changes the status. See [The case list](./cases), [Replying](./replying) and [Owners and statuses](./ownership).
4. **The customer stays in email.** Your reply goes out by SMTP as a normal message with the right threading headers. Their answer comes back and lands in the same case.

## Features

- **Email to case.** IMAP polling creates cases and appends replies, using `In-Reply-To` and `References`, the `Thread-Topic` header, the subject, or a `[#1234]` tag in the subject.
- **Shared case list.** Filter by status, search across subject, requester, tags and message bodies, and act on several cases at once: mark read or unread, change status, merge, or delete.
- **Case conversation.** Full message history for each case, attachments, inline images, and private notes that stay inside the helpdesk.
- **Replies that thread correctly.** Subject tag `[#1234]`, `In-Reply-To`, `References`, carried-over Cc recipients, your signature, and a copy in the IMAP Sent folder.
- **Retry for failed sends.** A message that could not be sent is flagged, and one click sends it again.
- **Multiple mailboxes.** Run several brands or teams, each with its own settings, signature and access list.
- **Roles.** **Admin** and **User**, with mailbox-level access for users.
- **Owners and statuses.** Claim a case or have an admin assign one. Statuses are `unassigned`, `active`, `waiting`, `closed` and `parked`.
- **Merge cases.** Combine duplicates into the oldest case, with every message in date order.
- **Notifications.** Browser notifications, [Pushover](https://pushover.net), and email, configured per person.
- **Sign-in options.** Local accounts, OpenID Connect single sign-on with group mapping, and passkeys.
- **Hupload integration.** [Hupload](https://github.com/ybizeul/hupload) can create an upload link for a case and list the files the customer sent.
- **Works on a phone.** The web app switches to a single-pane layout on small screens, with pull-to-refresh.
- **One process.** A Go server with the web app embedded, and MongoDB as the only dependency.

## What it is made of

Helpdesk is one Go process that serves a REST API and an embedded React web app, backed by MongoDB. Mail goes in and out over standard IMAP and SMTP. If you want the details, read the [architecture](../architecture) and the [data model](../data-model).

## Words used in this documentation

| Word | Meaning |
| --- | --- |
| **Case** | One conversation with a customer. Also called a ticket in the API and the database. |
| **Requester** | The customer who started the case, identified by their email address. |
| **Mailbox** | A support address that Helpdesk watches and sends from, together with its settings and the people who can see it. |
| **Owner** | The team member responsible for a case. |
| **Private note** | A message visible to the team only. It is never emailed. |

## Where to go next

- New here? [Install Helpdesk](./installation) and follow the [first steps](./first-steps).
- Setting it up for a team? See [Mailboxes](./mailboxes), [Users and access](./users) and [Sign-in](./authentication).
- Running it in production? See [Deployment](./deployment) and [Backups](./backups).
- Building against it? See the [HTTP API](../api).
