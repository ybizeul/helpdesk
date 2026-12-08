# Customer data: export and erase

Support cases are full of personal data. When a customer asks for a copy of what you hold about them, or for it to be deleted (GDPR articles 15, 17 and 20, and similar laws elsewhere), an admin can do both for one email address, in one place.

Open **Settings**, then **Tools**, then **Customer data**. Only admins see it. The same functions are in the [API](../api#customer-data).

::: warning This is a tool, not legal advice
Helpdesk makes the requests easy to carry out. Whether you must or may erase something, for example because you need to keep an invoice dispute, is for you and your data protection officer to decide.
:::

## Find a customer

Type the email address and choose **Find**. Helpdesk lists two kinds of case:

- **Cases started by the address.** The whole conversation is about this person, including your private notes.
- **Cases that only mention the address**, in the `From`, `To` or `Cc` of a message, for example someone copied on a colleague's request.

The match is on the email address, not the name, and it ignores upper and lower case. A customer who writes from two addresses needs two requests.

## Export

**Export (ZIP)** downloads an archive:

```
index.json                      what was exported, and when
cases/1042/case.json            the case, with all its messages
cases/1042/emails/000.eml       the original email of each message
cases/1042/attachments/...      the files
```

- For a case the customer started, every message is included. For a case that only mentions them, only the messages that name the address are, so the archive holds nothing about other people's conversations.
- **Private notes are included** by default, since notes about a person are personal data about them. Untick **Include private notes** to leave them out, for example when your legal advice is that they may be withheld.
- If something goes wrong halfway, the archive contains `EXPORT-FAILED.txt`. Run the export again.

## Erase

**Erase…** asks you to type the address again, then removes the cases the customer started. Choose how:

| Mode | What stays |
| --- | --- |
| **Delete cases** | Nothing. The case is gone. Its number is not reused. |
| **Keep empty cases** (`anonymize`) | The case number, mailbox, status, priority and dates, and for each message its date and whether it was private. The subject, name, address, bodies, original emails, attachments and thread identifiers are removed. The case is closed and marked erased. Use it to keep your statistics. |

In both modes the attachment files are deleted from the database. What happens to the emails on the mail server depends on **Also permanently delete the emails from the mail server**, which is ticked by default:

- **Ticked:** Helpdesk connects to the mailbox and deletes the emails of the erased cases for good, in the inbox folder, in the **Deleted folder** and in the **Sent folder**. It looks each message up by its `Message-ID` and expunges only those. This happens first: if the mail server cannot be reached, or a folder from the mailbox settings does not exist, **nothing is erased** and you get an error that says why, so you can fix it and run the erasure again. A mailbox without IMAP settings has nothing to purge, and is named in the result.
- **Unticked:** the source emails are only moved to the **Deleted folder**, when you set one.

Cases that only **mention** the address are never erased: they belong to other people. They are listed so you can open them and decide by hand.

You can see what an erasure would do first: in the API, send `"dry_run": true`. The result includes `mail_messages`, how many emails would be looked up on the mail server.

### What erasing does not reach {#what-erasing-does-not-reach}

Helpdesk can only act on its own database. For a complete erasure, also:

- **Check the mail server if you left the purge unticked.** Then the source emails are in the Deleted folder, and your replies are still in the Sent folder.
- **Mail that was never imported.** Only messages of the erased cases are purged. Older read mail that Helpdesk skipped (see [what is read](./email-to-case#what-is-read)) is not found. Gmail, and other servers that keep a message in "All mail" or a trash after it is deleted from a folder, may still hold a copy: empty those too.
- **Delete the customer's files in [Hupload](./hupload)**, if you use it. Helpdesk only stores the address of each share.
- **Let backups expire.** See [Backups](./backups). Older backups still hold the data.
- **Check free text.** Tags and a customer's name inside someone else's message are not searched for.

## Record of what was done

Each export and erasure is written to the `audit_log` collection with the date, the admin and the number of cases, messages and files. It holds no content and no address: the customer is a SHA-256 hash of the lower-case address. If a customer asks you to prove you acted, hash the address and look it up. See the [data model](../data-model#audit-log).

## Retention

Closed cases can be deleted automatically after a set number of days. See [Case retention](./retention). Erasing a customer is still a separate, immediate action, and it is the way to remove one customer's data on request.
