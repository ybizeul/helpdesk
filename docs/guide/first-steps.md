# First steps

Once Helpdesk is [running](./installation), these are the steps to go from an empty instance to a working support inbox.

## 1. Sign in

Open the address of your instance and sign in as `admin@localhost` with the password you gave in `INIT_PASSWORD`.

## 2. Name your helpdesk

Go to **Settings → Global → General**.

- **Site name** is shown in the top bar and on the sign-in page. With exactly one mailbox, the top bar shows that mailbox's name instead.
- **Website URL** is the address people use to reach Helpdesk, for example `https://helpdesk.example.com`. It is used to build the links in [notifications](./notifications), so set it.

## 3. Set up a mailbox

A new instance starts with one empty mailbox called **Default**. You can use it: in **Settings**, find **Mailboxes**, open **Default**, and change its **Mailbox Name** to something like `Support`. Or press **+** to create another one, and delete **Default** while it has no cases.

::: warning Do not leave Helpdesk without a mailbox
If no mailbox exists when Helpdesk starts, it creates **Default** again. Keep at least one, or delete it again after a restart.
:::

Then fill in the **Email** tab: the IMAP settings to read mail, and the SMTP settings to send replies. Press **Save Mailbox Settings**, then **Fetch Now** to check that mail comes in.

![The Settings page, with the global settings and a mailbox](../screenshots/06-settings.png)

See [Mailboxes](./mailboxes) for every field.

## 4. Add your team

In **Users**, add the people who will answer mail. Give each of them the mailboxes they may see. See [Users and access](./users).

If you use single sign-on, you can instead let people sign in with your identity provider and have their role and mailboxes follow their groups. See [Sign-in, OIDC and passkeys](./authentication).

## 5. Work a case

Open your mailbox from the left menu. New mail appears as cases, unread cases in bold.

- Click a case to open it below the list.
- Click the round owner avatar at the left of the case title to take the case (admins choose who gets it). Sending a reply also makes you the owner.
- Write a reply and press **Reply**, or **Reply & Close** to also close the case.

See [The case list](./cases) and [Replying and private notes](./replying).

![The case list, with a case open and the reply editor](../screenshots/03-acme-ticket-detail.png)

## 6. Set up notifications

Open your profile from the avatar at the top right, then **Notifications**, to turn on browser notifications, Pushover or email alerts. See [Notifications](./notifications).

## Good habits

- Set `JWT_SECRET` so sessions survive a restart.
- Remove `INIT_PASSWORD` after your first sign-in.
- Set the **Deleted folder** on each mailbox, so cases you delete are not imported again. See [Mailboxes](./mailboxes#folders).
- Back up MongoDB. Attachments and the original emails are stored there too ([Backups](./backups)).
