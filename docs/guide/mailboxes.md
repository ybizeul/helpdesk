# Mailboxes

A **mailbox** is a support address that Helpdesk reads and sends from. Each mailbox has its own connection settings, signature, cases, and list of people who may see it. Mailboxes are how you run several brands or teams in one instance. For example, ACME and Marvelous can each have their own inbox. All mailboxes share one sequence of case numbers.

Only admins can manage mailboxes, in **Settings → Mailboxes**.

![Settings, with the mailbox settings below the global ones](../screenshots/06-settings.png)

## Creating a mailbox

1. Open **Settings**, find **Mailboxes**, and press the **+** next to the title.
2. Enter a **Name**, such as `Support`, and press **Create**.
3. The mailbox appears as a tab. Fill in its **Email** tab, and press **Save Mailbox Settings**.

The mailbox's **slug** is made from its name: lowercase, with anything that is not a letter or a digit turned into a hyphen. `Marvelous Support` becomes `marvelous-support`. It appears in the address of the case list, `/#/mailbox/marvelous-support/tickets`. If the slug is taken, a suffix is added.

::: tip One mailbox or several
With **one** mailbox, the menu entry is called **Cases** and the top bar shows the mailbox's name. With **several**, each gets its own menu entry, with its own unread badge.
:::

## The Email tab

### General

| Field | Meaning |
| --- | --- |
| **Mailbox Name** | The name shown in the menu and in notifications. |
| **Slug** | The URL-friendly identifier. Changing it changes the address of the case list, and breaks bookmarks and old notification links. |
| **Enabled** | When off, Helpdesk stops fetching mail for this mailbox. Existing cases stay. |

### IMAP {#imap}

IMAP is how Helpdesk reads mail.

| Field | Meaning |
| --- | --- |
| **Host**, **Port** | The IMAP server. The port suggested is `993`. When none is saved, `993` is used with TLS and `143` without. |
| **TLS** | Connect over TLS from the start (also called IMAPS or SSL). Leave it on for port `993`. |
| **User**, **Password** | The login for the support address. |
| **Mailbox path** | The IMAP folder to read. Empty means `INBOX`. |

::: warning TLS means implicit TLS
The **TLS** switch connects with TLS from the first byte. Helpdesk does not upgrade a plain connection with STARTTLS for IMAP. With TLS off, the connection is not encrypted.
:::

### SMTP {#smtp}

SMTP is how Helpdesk sends your replies and its email notifications.

| Field | Meaning |
| --- | --- |
| **Host**, **Port** | The SMTP server. The port suggested is `587`. |
| **TLS** | Encrypt the connection. On port `465` it connects over TLS from the start. On any other port, such as `587`, it connects, then upgrades with STARTTLS. With TLS off, mail travels unencrypted. |
| **User**, **Password** | The login. When both are set, Helpdesk signs in with SMTP `PLAIN` authentication. Leave them empty for a server that does not ask. |
| **From** | The address shown as the sender, for example `support@example.com` or `Support <support@example.com>`. When empty, the SMTP user is used. |

A mailbox with no SMTP host can read mail but cannot send it. Replies written in Helpdesk are saved in the case but never sent. See [Replying](./replying#when-sending-fails).

### Folders {#folders}

Both folders are optional. **Browse** next to each field lists the folders of the IMAP account, using the connection settings currently in the form, so you can pick without typing.

| Folder | What it does |
| --- | --- |
| **Sent Folder** | Each reply sent from Helpdesk is also saved here, marked as read, so it shows in your normal mail client's Sent folder. |
| **Deleted Folder** | When a case is deleted, or a message is deleted from a case, the source email is moved here, so Helpdesk does not import it again at the next fetch. Without a Deleted folder, the email stays in the inbox, and a later fetch may import it again. |

### Poll interval

How often Helpdesk checks for new mail, in seconds. Empty means 60. With several mailboxes, the smallest interval applies to all of them. See [How email becomes a case](./email-to-case#polling).

### Saving and testing

Below the fields, **Last successful fetch** shows when Helpdesk last read the mailbox.

- **Save Mailbox Settings** stores the changes. They apply from the next fetch.
- **Fetch Now** reads the mailbox immediately, and reports **Fetched N new email(s)**. A connection or login problem shows as an error message. This is the quickest way to test your settings.

::: warning Credentials are stored as typed
IMAP and SMTP passwords are stored in MongoDB as typed, and admins receive them when the settings are loaded. People with the **User** role never receive them. Restrict access to your database, and use an account or an application password that is dedicated to Helpdesk.
:::

::: info Sign-in method
Helpdesk logs in with a user name and a password. It cannot sign in with OAuth 2, so a mail provider that only allows OAuth for IMAP or SMTP cannot be used directly. With providers that offer them, create an app password.
:::

## Signature {#signature}

The **Signature** tab holds a small rich-text editor with bold, italic, underline, lists and links. The signature is placed in every reply editor of this mailbox under a `--` line, and in the **New** case window. Agents can edit or remove it before they send. Press **Save Signature**.

## Access

The **Access** tab holds the **OIDC Group** of the mailbox. When someone signs in with single sign-on and the groups from the identity provider contain this name, the mailbox is added to their account. Matching ignores case. Leave it empty if you assign mailboxes by hand. This only ever **adds** a mailbox. It never takes one away. See [Sign-in, OIDC and passkeys](./authentication#groups).

To give a user access by hand, edit the user. See [Users and access](./users).

## Deleting a mailbox

At the bottom of the **Email** tab, **Delete Mailbox** asks for a confirmation. A mailbox that still has cases **cannot be deleted**: delete or merge its cases first. Deleting the mailbox removes it from every user's list of mailboxes.

## Next

- [How email becomes a case](./email-to-case)
- [Users and access](./users)
- [Troubleshooting](./troubleshooting#mail-is-not-coming-in)
