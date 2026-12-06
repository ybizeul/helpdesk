# Notifications

Helpdesk can tell you when mail arrives, in three ways. Each person chooses their own, in their [profile](./profile): click your avatar at the top right, choose **Profile**, then open the **Notifications** tab.

| Channel | Where it appears | Set up by |
| --- | --- | --- |
| [Desktop notifications](#desktop-notifications) | A notification from your browser. | You. |
| [Pushover](#pushover) | A push notification on your phone. | An admin sets the application token once, then you add your key. |
| [Email](#email) | A message in your own inbox. | You, once the mailbox can send email. |

## When notifications are sent

The server creates the Pushover and email notifications **when it fetches mail**: whenever a poll, or **Fetch Now**, creates a new case or adds a customer's message to an existing one. So a notification comes at most one polling interval after the email arrived (60 seconds unless the mailbox says otherwise).

Replies written by your own team do not trigger notifications.

People only hear about the mailboxes they can access. Admins can access all of them. See [Users and access](./users).

## Desktop notifications

Turn on **Enable desktop notifications**. Your browser asks for permission the first time.

- They work in the browser you turned them on in. The choice is stored in that browser, not in your account.
- They need a secure address: `https://`, or `localhost`. On plain `http://` the browser refuses, and Helpdesk tells you **Desktop notifications require a supported browser and a secure context**.
- They appear while Helpdesk is open in a tab. The case list reloads every minute, and shows a notification for each unread case it had not shown before. Closing the tab stops them. For alerts that reach you anywhere, use Pushover or email.

A notification reads **New case #1042**, with the subject and the sender. When the browser cannot show a notification, Helpdesk shows the same text as a message inside the page.

## Pushover

[Pushover](https://pushover.net) sends push notifications to a phone. It takes two keys:

1. **An admin** creates an application on pushover.net, and pastes its **API token** into **Settings → Global → Notifications**, in the **Pushover API token** field. This is done once for the whole helpdesk.
2. **Each person** pastes their own **Pushover user key** in their profile, under **Pushover notifications**, and presses **Save**. Clear the field to stop.

Without the application token, nobody receives Pushover notifications, even with a user key.

Everyone who has a key and can access the mailbox receives:

- **New case in Support from Alice Martin** for a new case,
- **Alice Martin replied to case #1042** for a reply.

When **Website URL** is set in **Settings → General**, the notification carries an **Open case** link to the case.

## Email

Under **Email notification**, tick what you want to receive:

| Option | You receive an email when |
| --- | --- |
| **New cases** | A new case is created. |
| **Reply to my cases** | A customer replies to a case you own. |
| **Any email** | Any incoming message arrives, new case or reply. It includes everything the two options above do. |

The email goes to the address of your account, and is sent through the **SMTP settings of the mailbox** it is about. A mailbox without SMTP cannot send notification emails, and the failure is only written in the server log.

Subjects look like this:

- `[Support] New case #1042 open for alice@example.com`
- `[Support] New reply on #1042 from alice@example.com`

The body gives the mailbox, the case number and the sender, and an **Open case** link when **Website URL** is set.

Press **Save** after changing the boxes.

## The case link

Links in notifications look like `https://helpdesk.example.com/#/mailbox/support/tickets/<id>`. They are built from **Website URL** and the mailbox's slug. When **Website URL** is empty, notifications are sent without a link.

## Next

- [Your profile](./profile)
- [Mailboxes](./mailboxes)
