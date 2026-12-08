# Known limits

Helpdesk does a focused job, and it has edges. This page lists the ones that most often surprise people, so you can plan around them.

## Mail

- **No OAuth for mail.** Helpdesk signs in to IMAP and SMTP with a user name and a password. A provider that only allows OAuth 2 cannot be used directly. Use an application password.
- **IMAP over TLS only.** The **TLS** switch is implicit TLS (port `993`). There is no STARTTLS for IMAP. SMTP supports both modes.
- **Polling, not push.** New mail is found by polling, every 60 seconds by default. A single interval applies to all mailboxes: the shortest of them.
- **Messages without a `Message-ID` are skipped.** Almost every mail client adds one, but some scripts and devices do not.
- **First fetch reads unread mail only.** Older mail that is already marked as read is not imported. See [What is read](./email-to-case#what-is-read).
- **Attachment size on replies.** A reply can have up to 10 files, 10 MB each and 20 MB in total. For larger files, use [Hupload](./hupload). Private notes cannot have attachments.
- **A mailbox without SMTP looks like it sends.** The reply is saved in the case, but no email leaves. See [Replying](./replying#when-sending-fails).
- **Large messages.** The original email of each message is stored inside its case, and MongoDB limits one document to 16 MB. A case that accumulates very large mails can reach that limit.

## Cases

- **A mailbox with cases cannot be deleted.** Delete or merge its cases first.
- **Deleting is permanent.** Deleted cases and messages cannot be restored from Helpdesk. The source email goes to the **Deleted folder** of the mailbox, when you set one.
- **Merging cannot be undone.**
- **Erasing a customer does not reach Hupload or backups,** and reaches the mail server only for messages of the erased cases. See [Customer data](./customer-data#what-erasing-does-not-reach).
- **Search is a phrase search of whole words.** At most 50 cases come back. See [Searching](./search).
- **One owner per case.** There is no SLA timer or automatic assignment.

## Accounts and sign-in

- **A role change applies at the end of the session.** The role is carried in the 24-hour session token, so a deleted or demoted user keeps their access until the session ends. Changing `JWT_SECRET` ends all sessions at once.
- **SSO sets the role at every sign-in.** With no **Admin Group Name**, everyone who signs in with SSO becomes a **User**. See [Groups](./authentication#groups).
- **Mailbox groups only add.** A mailbox obtained through an SSO group is not removed when the person leaves the group. Remove it by hand in **Users**.
- **Signing out is local.** It does not end the session at the identity provider.
- **Passkeys belong to a host name.** Moving Helpdesk to another domain means registering passkeys again.

## Running it

- **Single instance.** SSO and passkey sign-ins in progress, and the sign-in rate limit, live in memory. See [Run a single instance](./deployment#run-a-single-instance).
- **Health endpoints.** `/livez` and `/readyz` exist in the code, but the single binary does not route them to the API, so they do not check MongoDB. See [Health checks](./deployment#health).
- **Secrets are stored as typed.** Mailbox passwords, the OIDC client secret and API keys are kept in MongoDB without encryption. Protect the database and its [backups](./backups).
- **Slow start on a large database.** At every start, before it listens, Helpdesk parses again the original email of every message. Plan for a longer start as your history grows.
- **The image is `linux/amd64`.** On an ARM machine, run a release binary, or let Docker emulate.
- **Closed cases are kept unless retention is on.** With retention disabled (the default), closed cases stay in the database. Turn on [case retention](./retention) to delete them after a set number of days. Plan the size of your storage accordingly, since attachments and original emails are in MongoDB.

## Next

- [Troubleshooting](./troubleshooting)
- [Architecture](../architecture)
