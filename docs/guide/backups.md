# Backups

Everything Helpdesk knows is in one MongoDB database, named `helpdesk` unless you changed `MONGO_DB`. There are no files to save on the Helpdesk server itself: attachments and the original emails are stored in the database too.

## What is in the database

| Collection | Contents |
| --- | --- |
| `tickets` | The cases, with all their messages, and a copy of every original email. |
| `attachments` | The files attached to messages. |
| `users` | Accounts and notification preferences. |
| `passkeys` | The public part of registered passkeys. |
| `mailboxes` | Mailboxes, with their IMAP and SMTP settings and passwords. |
| `settings` | A single document with global settings, including the OIDC client secret, the Hupload API key and the Pushover token. |
| `counters` | The case number sequence. |
| `audit_log` | A record of customer data exports and erasures. |

See the [data model](../data-model) for the fields.

## What is not in the database

- **The environment**: `JWT_SECRET`, `MONGO_URI` and the other [variables](../configuration). Keep them with your deployment files or in your secret manager. Without the same `JWT_SECRET`, restoring is still fine, but everybody has to sign in again.
- **Files uploaded to Hupload**, if you use the [integration](./hupload). Back up Hupload separately. Helpdesk only stores the address of each share.
- **Your mail server.** Do not count on it as a backup of the cases. Mail you delete from a case is moved out of the inbox (see the [Deleted folder](./mailboxes#folders)), and your provider may purge old mail.

::: info Erased data stays in older backups
[Erasing a customer](./customer-data) removes their data from the database, not from backups taken before. Keep backups for a limited time, and if a backup is restored, erase again whoever was erased since: the `audit_log` tells you who, as hashes of their addresses.
:::

::: warning Treat backups as secrets
A backup contains mailbox passwords, the single sign-on client secret, API keys, and every customer email. Store backups encrypted, with the same care as the database itself.
:::

## Take a backup

With the MongoDB tools installed, one compressed file for the whole database:

```sh
mongodump --uri="mongodb://localhost:27017/helpdesk" \
  --gzip --archive="helpdesk-$(date +%F).archive.gz"
```

With the MongoDB container from the [installation](./installation#run-with-docker) example:

```sh
docker exec helpdesk-mongo mongodump --db helpdesk --gzip --archive \
  > "helpdesk-$(date +%F).archive.gz"
```

Helpdesk can keep running during a dump. Run it from a scheduled job, copy the result off the machine, and test a restore from time to time.

If you use a managed MongoDB service, use its snapshots and point-in-time recovery instead.

## Restore a backup

Stop Helpdesk first, so nothing writes while you restore.

```sh
mongorestore --uri="mongodb://localhost:27017" \
  --gzip --archive=helpdesk-2026-01-15.archive.gz --drop
```

or, in the container:

```sh
docker exec -i helpdesk-mongo mongorestore --gzip --archive --drop \
  < helpdesk-2026-01-15.archive.gz
```

`--drop` replaces the existing collections with the ones from the backup. Then start Helpdesk again. It rebuilds any missing index when it starts, and carries on polling mailboxes from the point stored in each mailbox.

## Before an upgrade

Take a backup, and keep it until you are sure the new version works. See [Upgrading](./deployment#upgrading).

## Next

- [Deployment](./deployment)
- [Data model](../data-model)
