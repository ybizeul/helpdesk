# The case list

The case list is where the team spends its day. It shows every case in a mailbox, and opens the selected one right below it.

![A mailbox's case list, with the selected case open below it](../screenshots/02-acme-ticket-list.png)

## Getting around

The menu on the left holds:

| Entry | What it shows |
| --- | --- |
| **Dashboard** | Counts of cases by status. See [Dashboard](#dashboard). |
| **Cases** or one entry per mailbox | The case list. With a single mailbox the entry is called **Cases**. With several, each mailbox gets its own entry named after it. |
| **Users** and **Settings** | Admins only. See [Users and access](./users) and [Mailboxes](./mailboxes). |

A round badge next to a mailbox counts its **unread** cases that are not closed or parked. It shows `99+` above ninety-nine, and refreshes every minute.

The page follows your system's light or dark mode.

## The layout

On a computer, the list is on top and the open case is below it. Drag the thin line between them to give more room to one or the other. Your choice is remembered in the browser.

On a phone, you see one pane at a time: the list, or the open case with a back arrow.

## Reading the list

| Column | Meaning |
| --- | --- |
| Checkbox | Select the case for a bulk action. |
| **Owner** | The round avatar of the person who owns the case, or a grey `U` when nobody does. Hover for the name. |
| **#** | The case number. |
| Grey pill | The number of messages in the case, private notes included. |
| **Subject** | The subject of the case. |
| **Requester** | The customer's name, or their address when no name is known. |
| **Updated** | How long ago the case last changed. |
| **Status** | `unassigned`, `active`, `waiting`, `closed` or `parked`. Click the heading to filter. |

**Unread cases are in bold.** A case is unread when it was just created, or when the customer replied. Opening a case marks it as read.

Cases are sorted by status first, in this order: `unassigned`, `active`, `waiting`, `closed`, `parked`. Within a status, unread cases come first, then the most recently updated.

On a phone, each row shows the avatar, the message count, the number and subject, the requester, the age, and a one-letter status.

### Filtering by status

Click **Status** in the table heading, or the filter icon on a phone.

| Filter | Shows |
| --- | --- |
| **All open** (default) | Every case except `closed` and `parked`. |
| **All** | Every case. |
| **Unassigned**, **Active**, **Waiting**, **Closed**, **Parked** | Only that status. |

The filter icon turns blue when a filter other than **All open** is applied. To search, see [Searching](./search).

### Refreshing {#refreshing}

The list reloads by itself every minute. You can also press the refresh button next to the title, or pull the list down on a phone.

For admins, that button also asks the server to **fetch new email** for the mailbox before reloading, so you do not have to wait for the next poll. For other users the server refuses the fetch, and the list is simply reloaded.

When the list reloads and finds new unread cases, Helpdesk shows a notification for each of them, as a browser notification if you turned them on, or a message in the page otherwise. See [Notifications](./notifications).

## Opening a case

Click a row. The header of the case shows, from left to right:

- the **owner** avatar. See [Owners and statuses](./ownership),
- the case **number**. Click it to copy a direct link to the case, for example `https://helpdesk.example.com/#/tickets/1042`. The link opens the case in the right mailbox for anyone who can see it,
- the **subject**, which you can edit in place. Press Enter, or click elsewhere, to save,
- the **status** badge. Click it to change the status.

Below the header come the reply editor (see [Replying and private notes](./replying)) and then the messages, **newest first**.

### Reading messages

Each message has a header with its subject, sender, recipients, Cc, and how long ago it arrived. Attachments are listed as links in the header, and images are shown in the message. Click an image to open it larger. Messages you sent are marked with your mailbox's address. Private notes have a red header and a **Private Note** badge.

When a reply includes the earlier conversation, Helpdesk folds it. Press **Show quoted text** below the message to read it. Forwarded Gmail messages, and replies written below or between the quoted lines, are shown in full.

Two small buttons sit on each message:

- **Delete message** removes one message from the case. The source email is moved to the mailbox's Deleted folder, if one is set, so it is not imported again.
- **Re-send** appears on messages you sent. It sends the same message again to the requester.

## Creating a case yourself

Press **New** above the list to write to someone first. Fill in:

| Field | Notes |
| --- | --- |
| **Recipient Name** | Optional. When empty, the part of the address before the `@` is used. |
| **Recipient Email** | Required, and must look like an address. |
| **Subject** | Required. |
| **Message** | Optional. Your mailbox's signature is already in the editor. |

When you write a message, it is sent right away, and the case starts as `waiting` with you as its owner. Its subject is sent as `[#1043] Your subject`. If you leave the message empty, the case is created without sending anything, as `unassigned`.

## Working on several cases at once

Tick the checkboxes, or the one in the heading to select everything shown. A bar of actions replaces the **New** button:

| Action | Effect |
| --- | --- |
| **Read** and **Unread** | Mark the selected cases as read or unread. |
| **Status** | Set the same status on all of them. For **Parked**, the number of days applies to all of them. |
| **Merge** | Combine two or more cases into one. See [Merging cases](./ownership#merging-cases). |
| **Delete** | Delete the selected cases for good. Admins only. |

## Dashboard

The **Dashboard** shows one tile each for the **Total** number of cases and for each status. Admins see every mailbox. Other users see only the mailboxes they can access, and a user with no mailbox sees zeros.

![The dashboard](../screenshots/01-dashboard.png)

## Next

- [Replying and private notes](./replying)
- [Owners, statuses and merging](./ownership)
- [Searching](./search)
