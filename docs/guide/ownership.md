# Owners, statuses and merging

Three things tell the team where a case stands: who owns it, what its status is, and whether it has been merged into another one.

## Owners

The **owner** is the team member responsible for a case. It is shown as a round avatar in the case list and at the left of the case header. A grey `U` means nobody owns the case.

| You are | What the owner avatar does |
| --- | --- |
| A **User** and the case has no owner | Click it to take the case. The tooltip says **Assign to me**. |
| A **User** and the case has an owner | It only shows who owns it. |
| An **Admin** | Click it to pick anyone who may work on the case. The list contains the admins and the users who have access to the case's mailbox. |

The owner changes in these ways:

- Someone takes the case, or an admin assigns it.
- Someone **sends a reply**. The replying person becomes the owner, even if the case belonged to someone else.
- An admin **deletes the owner's account**. The owner is cleared. The status stays as it was.

Taking or assigning a case that is `unassigned` makes it `active`. A case in any other status keeps its status.

The server checks that an assigned owner is allowed to see the case's mailbox, so you cannot hand a case to someone who cannot open it.

## Statuses

Every case has one of five statuses. Click the status badge in the case header to change it, or use **Status** in the bulk actions bar of the list.

| Status | Colour | Meaning |
| --- | --- | --- |
| `unassigned` | grey | New, or the customer replied, and nobody owns the case. It needs someone to pick it up. |
| `active` | orange | Someone owns the case and it needs their attention. |
| `waiting` | green | The team replied and is waiting for the customer. |
| `closed` | black | Done. |
| `parked` | dark grey | Set aside for a number of days, but not closed. |

`closed` and `parked` cases are hidden from the default **All open** list. They are not counted in a mailbox's unread badge either. Use the status filter, or [search](./search), to find them.

### Parking a case

When you set a case to `parked`, Helpdesk asks for how many days, from 1 to 3650. Once that period has passed, the case becomes `active` again, with the private note **Case back to active after being parked 7 days**. Helpdesk checks once a day.

If the status changes before then, because the customer replied or someone changed it, the period is forgotten and no note is added. Cases that were parked before Helpdesk asked for a period stay parked until someone changes their status.

### How the status changes by itself

| What happens | New status |
| --- | --- |
| A new email opens a case | `unassigned` |
| A customer writes to a case that has an owner | `active` |
| A customer writes to a case that has no owner | `unassigned` |
| Someone takes or is assigned an `unassigned` case | `active` |
| Someone sends a reply | `waiting` |
| Someone presses **Reply & Leave Active** | `active` |
| Someone presses **Reply & Close** | `closed` |
| The period of a `parked` case has passed | `active` |
| Someone creates a case with **New** and writes a message | `waiting` |

A customer's reply changes the status whatever it was, `closed` and `parked` included. You never need to reopen a case by hand when the customer answers. A private note changes nothing.

A case's closed timer starts when it becomes `closed`. Any change to a case that is not closed, such as a reply, a customer's email or a new status, clears the timer. Closing it again starts the timer over. This matters only when [case retention](./retention) is on.

## Merging cases

Customers sometimes write twice about the same problem, or a new thread starts when the old one should have continued. **Merge** combines the cases into one.

1. In the list, tick two or more cases.
2. Press **Merge** in the bar of actions.

What happens:

- The case with the **lowest number** survives. The others are deleted, and their numbers disappear.
- Every message from all the cases, private notes included, is put in the survivor in date order.
- The survivor takes the **subject** of the case that holds the newest message.
- The survivor is marked unread. Its owner, status and mailbox stay as they were on the surviving case.

A notification confirms with **Merged 3 cases into #1042**.

::: warning Merging cannot be undone
The other cases are deleted for good. Only merge cases that belong to the same mailbox: the surviving case keeps its own mailbox, so messages from another mailbox would end up there.
:::

After a merge, a customer who replies to an old message still reaches the surviving case, because the message IDs of the merged messages are all in it. A message that only carries the `[#N]` tag of a deleted case does not find it, and opens a new case.

## Deleting cases

Admins can delete cases: tick them in the list and press **Delete**, then confirm. On a phone, an admin can use the trash icon in the header of the open case.

Deleting a case removes its messages and moves the source emails to the mailbox's Deleted folder, if one is configured. See [Mailboxes](./mailboxes#folders). This cannot be undone.

## Next

- [Searching](./search)
- [Notifications](./notifications): "Reply to my cases" follows the owner.
- [Users and access](./users)
