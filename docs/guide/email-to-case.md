# How email becomes a case

Helpdesk turns the mail that arrives in a mailbox into numbered cases. This page explains what is read, how a message finds its case, and what changes when a customer writes back.

## Polling

A background loop reads every mailbox that is **enabled** and has an IMAP host. After each pass it waits for the shortest **Poll interval** among those mailboxes (60 seconds when none is set), then starts again. So with several mailboxes, the fastest interval applies to all of them.

You can also fetch on demand:

- In a mailbox's settings, **Fetch Now** (admins).
- In the case list, the refresh button next to the **Cases** title, or pull down on a phone. Only admins can trigger a fetch. For everyone else the server refuses it and the list just reloads. See [The case list](./cases#refreshing).

IMAP connections that fail for a temporary reason (a timeout, a reset connection, an unexpected end of stream) are retried up to three times with a growing delay. Authentication errors are not retried.

## What is read

For the first fetch of a mailbox, Helpdesk reads the **unread** messages in the configured IMAP folder (`INBOX` unless you chose another). On later fetches it reads everything received since the last successful fetch, **plus** any message still unread, so older unread mail is not missed.

Once a message is imported, Helpdesk marks it as read on the mail server. A message without a `Message-ID` header is skipped, and a message whose `Message-ID` is already in a case is never imported twice.

::: tip Importing older mail
Only unread mail is picked up on the first fetch. To bring older messages in, mark them as unread in the mailbox before the first fetch.
:::

## Which case does a message belong to?

Helpdesk tries these checks in order and stops at the first match:

| # | Check | Matches when |
| --- | --- | --- |
| 1 | **`In-Reply-To` and `References`** | Any of the referenced message IDs is a case's original message ID or the ID of any message in the case. This covers normal mail clients. |
| 2 | **`Thread-Topic`** | The message has the same `Thread-Topic` as an existing case from the same sender. This covers Outlook threads. |
| 3 | **Subject** | After removing reply and forward prefixes, the subject equals an existing case's subject and the sender is the same. |
| 4 | **`[#1234]` in the subject** | A case numbered `1234` exists. The sender does not matter. |

The prefixes removed in check 3 include `Re:`, `Fwd:`, `FW:`, and the German `AW:` and `WG:`, the Scandinavian `SV:` and `VS:`, and the French `TR:`.

If nothing matches, a **new case** is created.

::: warning A `[#1234]` tag matches from anyone
Check 4 does not look at who sent the message. Anybody who writes `[#1234]` in a subject adds their message to case 1234. This is what makes the tag in your outgoing subjects work when a forwarding or a mail client strips the thread headers, but it also means that case numbers should not be treated as secrets.
:::

## A new case

A new case gets:

| Field | Value |
| --- | --- |
| **Number** | The next number in the sequence, which starts at **1000**. If the subject carries a `[#N]` tag and no case with that number exists, `N` is used instead and the sequence moves past it, so later cases cannot collide. |
| **Subject** | The subject of the first message. |
| **Requester** | The sender's address and display name. |
| **Status** | `unassigned`. |
| **Priority** | `normal`. |
| **Unread** | Yes, so it shows in bold and counts in the mailbox badge. |
| **Mailbox** | The mailbox it was read from. |

The sender's name is decoded from RFC 2047 encoded headers, so names and subjects with accents or non-Latin scripts display correctly.

## A reply to an existing case

When the message belongs to an existing case, it is added to the conversation, and:

- the case becomes **unread** again,
- its **status** is reset: to `active` if the case has an owner, to `unassigned` if it does not,
- the requester's name is filled in if it was missing.

This applies to cases in any status, including `closed`, `parked` and `waiting`. A customer's reply always puts the case back in front of the team.

## What is stored from a message

- The **plain text** and **HTML** versions of the body.
- The **To** and **Cc** addresses.
- **Attachments**, stored separately in the database. Images referenced by the message are shown inline, and the others are listed as links in the message header.
- The **original raw email**, kept with the message so that parsing can be corrected later.

## Notifications

When a fetch creates or updates cases, Helpdesk sends [notifications](./notifications) to the people who asked for them.

## Deleting cases and messages

When an admin deletes a case, or anyone deletes a message from a case, Helpdesk moves the source email to the mailbox's **Deleted folder** on the IMAP server, if one is configured. That way the message is not imported again on the next fetch. See [Mailboxes](./mailboxes#folders).

## Next

- [The case list](./cases)
- [Replying and private notes](./replying)
- [Mailboxes](./mailboxes)
