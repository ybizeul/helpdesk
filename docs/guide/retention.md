# Case retention

Retention decides how long a **closed** case is kept. It is off by default, so closed cases stay forever. Turn it on to delete them automatically after a number of days.

Only admins can change it, in **Settings → Global → Retention**.

| Setting | Meaning |
| --- | --- |
| **Enable case retention** | Off: closed cases are kept forever. On: closed cases are deleted after the number of days below. |
| **Delete closed cases after (days)** | How long a case stays closed before it is deleted. At least 1. |

Press **Save Retention Settings**.

## What is deleted

When retention is on, a case is deleted once it has been `closed` for the set number of days. Deleting a case removes:

- the case, with its messages, private notes and original emails,
- its attachment files in the database,
- its emails on the mail server: in the inbox, the **Deleted folder** and the **Sent folder** of its mailbox. Each message is looked up by its `Message-ID`, and only those are removed, as with [customer erasure](./customer-data#erase).

Emails are deleted for good on the mail server. They are not moved to the Deleted folder.

## When the timer runs

- The timer starts when a case becomes `closed`, by any means: **Reply & Close**, the status menu, or a bulk action.
- Any change to a case that is not closed clears the timer. This includes a customer's reply, which reopens the case, and a status change to `waiting`, `active`, `unassigned` or `parked`.
- Closing the case again starts the timer from the beginning.

Cases that were already closed before this feature existed start their timer when the server first runs this version, using their last update date.

## When it runs

Helpdesk checks once an hour, in the background. A case is deleted at the first check after its time is up, so it can be up to an hour late.

If the mail server of a mailbox cannot be reached, the cases of that mailbox are **not deleted**. Helpdesk tries again at the next check, so the emails are always removed before the cases. Other mailboxes are not affected. Check the server log for the error if cases stay.

## Things to know

- Deleting is permanent. Deleted cases cannot be restored from Helpdesk. Backups taken before the deletion still hold them, see [Backups](./backups).
- Non-closed cases, and `parked` cases, are never deleted by retention, however old they are.
- Erasing a customer is still a separate action, for an immediate request. See [Customer data](./customer-data). A case emptied with **Keep empty cases** is closed, so retention deletes it too once its days are up. If you need the empty cases kept for statistics, leave retention off or use a longer period.
- The number of days is stored in the database with the other global settings, see [Configuration](../configuration#settings-in-the-web-app).
