# Replying and private notes

Open a case and the reply editor is right below its header, above the messages.

![A case with the reply editor open](../screenshots/03-acme-ticket-detail.png)

## The editor

Above the editor, Helpdesk shows what will be sent: the **Subject**, the **To** address, and the **Cc** addresses, if any.

The toolbar offers bold, italic, underline, strikethrough, bulleted and numbered lists, links, quotes, inline code and code blocks. Your mailbox's [signature](./mailboxes#signature) is already in the editor under a `--` line, and comes back after each message you send.

**Pasting an image** into the editor inserts it in the message. Large images are scaled down to at most 900 pixels on their longest side, and they travel with the email as inline images, so the customer sees them in the message itself.

### Attaching files

Other files, such as a PDF or a spreadsheet, go along with the reply as real email attachments. Add them in any of these ways:

- **Paste** a file you copied in your file manager.
- **Drag and drop** files onto the editor.
- Press the **paperclip** button in the toolbar and pick files.

Attached files are listed under the editor, and the **×** on a file removes it. A reply can have up to 10 files, with at most 10 MB per file and 20 MB in total. A file over a limit is skipped, with a message saying why. If sending fails, the text and the files stay in the editor so you can try again.

The files are saved with the message, so you can download them from the case later, and **Retry sending** and **Re-send** include them. Images that you paste or drop still go into the message itself.

::: info Private notes have no attachments
A [private note](#private-notes) cannot have files. For files the customer needs to send you, use [Hupload](./hupload).
:::

## Sending a reply

| Button | What it does |
| --- | --- |
| **Reply** | Sends the message, and sets the status to `waiting`. |
| **Reply & Leave Active** | Sends the message, and sets the status to `active`, even if the email could not be sent. |
| **Reply & Close** | Sends the message, and sets the status to `closed`, even if the email could not be sent. Not shown on a case that is already closed. |
| **Add Private Note** | Saves the text as a [private note](#private-notes) and sends nothing. |

On a phone, the buttons are icons: a note, a send arrow, a send arrow with an **A** for **Reply & Leave Active**, and a send arrow with a **C** for **Reply & Close**.

When you send a reply, in this order:

1. The message is saved in the case, and you become the **owner**, even if someone else was. The status becomes `waiting`.
2. If the mailbox has SMTP settings, Helpdesk sends the email.
3. If sending works, the message is marked as delivered and a copy is saved in the mailbox's **Sent folder** over IMAP, when one is configured.

### What the customer receives

| Part | Value |
| --- | --- |
| **From** | The mailbox's SMTP **From** address, or its SMTP user when no From is set. |
| **To** | The requester, with their name when it is known. |
| **Cc** | The Cc recipients of the most recent incoming message that had any, without your own mailbox address and without the requester. |
| **Subject** | `Re: [#1042] Original subject`. The `[#1042]` tag is not repeated if the subject already has it. Prefixes such as `AW:`, `SV:` or `TR:` are turned into a single `Re:`. The first message on a case that has none yet is sent as `[#1043] Subject`, without `Re:`. |
| **Threading** | `In-Reply-To` is the last known message ID of the conversation, `References` lists every known message ID, and `Thread-Topic` and `Thread-Index` follow Outlook's conventions. Replies group correctly in common mail clients. |
| **Body** | Both a plain-text and an HTML version, with styled quotes and code blocks. |

The `[#1042]` tag is what lets the customer's next message find its case even if their mail client drops the threading headers. See [How email becomes a case](./email-to-case#which-case-does-a-message-belong-to).

### When sending fails

If the SMTP server refuses the message, the reply **stays in the case**, and Helpdesk flags it:

- an **Unsent** badge appears in the message header,
- a red banner says **Failed to send** with the error from the server,
- a **Retry sending** button in the banner tries again.

A message that was delivered shows a **Re-send** button instead. Use it to send the same message a second time.

::: warning A mailbox without SMTP settings
If a mailbox has no SMTP host, a reply is still saved in the case, and it looks as if it was sent, but **no email goes out**. Set up SMTP before your team starts replying. See [Mailboxes](./mailboxes#smtp).
:::

## Private notes

A **private note** is a message that only the team can see. Use it to hand over context, record what you tried, or keep a link.

- Write it in the editor and press **Add Private Note**.
- It appears in the conversation with a **red header** and a **Private Note** badge.
- It is never emailed, and it does not change the status or the owner.
- It counts in the message count shown in the case list.

You can delete a note with the trash button in its header.

## Deleting a message

The trash button in a message header deletes that message from the case. The email it came from is moved to the mailbox's Deleted folder, when one is set. This applies to every message and cannot be undone.

## Next

- [Owners, statuses and merging](./ownership)
- [Customer file uploads with Hupload](./hupload)
- [Troubleshooting](./troubleshooting#replies-are-not-sent)
