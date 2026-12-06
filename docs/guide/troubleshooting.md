# Troubleshooting

Start with the log. Helpdesk writes it to the standard output, so with Docker it is `docker logs helpdesk`. Fetch problems name the mailbox that failed, for example `background email fetch failed`. Set `DEBUG=1` for more detail about single sign-on groups.

## Helpdesk does not start

| In the log | What it means |
| --- | --- |
| `failed to connect to MongoDB` | `MONGO_URI` is wrong, or MongoDB is not ready. Helpdesk waits 10 seconds, then exits. Use a restart policy so it comes back once the database is up. |
| `failed to create indexes` | MongoDB refused to build one of the required indexes. The message after it says why. |
| `server error` with `address already in use` | Another program uses the port. Change `LISTEN_ADDR`, for example `:9090`. |
| `ticket search index not built` | Not fatal. See [Search does not find anything](#search-does-not-find-anything). |

With a large database, the start can take a few minutes before the server answers, because Helpdesk reads every stored email first. See [Architecture](../architecture#startup).

## I cannot sign in {#i-cannot-sign-in}

| What you see | What to do |
| --- | --- |
| **invalid email or password** | The email has to be typed as it was saved. The first account is `admin@localhost`. |
| **too many login attempts, please try again later** | Eight failed attempts block that email address, from that network address, for 15 minutes. Wait, or restart Helpdesk, which clears the counters. |
| **local login is disabled** | An admin turned on **Disable Local Login**. Use the single sign-on button. See [Disabling password sign-in](./authentication#disable-local-login) for the way out if the provider does not work. |
| You are sent back to the sign-in page after a day | Sessions last 24 hours. If it happens much more often, `JWT_SECRET` is not set, and every restart ends the sessions. |
| The sign-in page loops back to your provider | **Disable Local Login** is on and you are still signed in at the provider. Sign out there, or use another account. |

### I forgot the admin password, or never knew it

Start Helpdesk once with `INIT_PASSWORD` set to a new password. At each start with `INIT_PASSWORD`, the password of the first admin account found in the database is set to this value. The log line `admin password reset via INIT_PASSWORD` gives the email of the account that was changed. Sign in with it, change your password in your [profile](./profile), and remove the variable.

If every admin is locked out of single sign-on only, see [Disable Local Login](./authentication#disable-local-login).

### Single sign-on does not work

| What you see | Likely cause |
| --- | --- |
| The provider says the **redirect URI** is not valid | The address registered at the provider is not exactly the **Callback URL** shown in the settings. Behind a proxy, check that `Host` and `X-Forwarded-Proto: https` reach Helpdesk. See [Deployment](./deployment#run-it-behind-a-reverse-proxy). |
| **oidc account does not provide an email claim** | The provider sends no `email`. Add the `email` scope or mapper, and make sure the account has an address. |
| The person gets the **User** role when they should be an admin | **Admin Group Name** is empty or misspelled, or the provider does not send a `groups` claim. Turn on `DEBUG=1` and read the groups in the log. |
| An existing admin became a **User** after signing in with SSO | See the warning in [Groups](./authentication#groups). Set **Admin Group Name** first, and sign in with a local admin to promote the person again. |
| The person has no mailbox | The **OIDC Group** of the mailbox is not among the person's groups, or it is empty. |

### Passkeys do not work

- The page must be on HTTPS, or on `localhost`.
- The host name must be the one used when the passkey was registered.
- Behind a proxy, `X-Forwarded-Proto: https` must reach Helpdesk.

See [Passkeys](./authentication#passkeys).

## Mail is not coming in {#mail-is-not-coming-in}

Go to **Settings**, open the mailbox, and press **Fetch Now**. The result tells you most of what you need:

| Result | What to check |
| --- | --- |
| **Fetched 0 new email(s)** | The connection works. Check that the mail is **unread**, is in the folder named in **Mailbox path**, and is not a message without a `Message-ID`. Mail that was already marked as read when Helpdesk first fetched is not imported. See [What is read](./email-to-case#what-is-read). |
| An `imap login` error | The user or password is wrong. For many providers you need an application password. A provider that only accepts OAuth cannot be used. |
| A connection error, a timeout, or `EOF` | Host or port is wrong, a firewall blocks the connection, or **TLS** does not match the port. Port `993` needs **TLS** on, port `143` needs it off. Helpdesk never upgrades with STARTTLS for IMAP. |
| An error about the folder | **Mailbox path** names a folder that does not exist. Use **Browse** to pick one. |

If **Fetch Now** works but nothing arrives by itself:

- **Enabled** is off for the mailbox, or the IMAP host is empty. Such a mailbox is not polled.
- Look at **Last successful fetch**. If it keeps moving, polling works.
- The interval is too long. With several mailboxes, the smallest **Poll interval** applies to all.

### A message does not land in the case I expected

Matching follows a fixed order, described in [Which case does a message belong to?](./email-to-case#which-case-does-a-message-belong-to). The most frequent causes are a customer's mail client that drops `In-Reply-To` and `References` (put the `[#1234]` tag in the subject), or a reply sent from a different address than the original sender. You can fix it afterwards with [merging](./ownership#merging-cases).

### A deleted message came back

The email stayed in the inbox, and was imported again. Set a **Deleted Folder** on the mailbox, so deleted mail moves out of the way. See [Folders](./mailboxes#folders).

## Replies are not sent {#replies-are-not-sent}

A reply that could not be sent stays in the case with an **Unsent** badge, and a banner shows the exact error. Fix the cause, then press **Retry sending** in the banner.

| Error | What to check |
| --- | --- |
| `SMTP not configured` | The mailbox has no SMTP host. The reply is saved, but nothing is sent. Add the host in the mailbox's **SMTP** settings. |
| `smtp dial` or `smtp tls dial` | Host or port is wrong, or a firewall blocks the connection. |
| `smtp starttls` or a TLS error | The **TLS** switch does not match the port. Port `465` connects with TLS from the start. Other ports, such as `587`, upgrade with STARTTLS, and need **TLS** on. |
| `smtp auth` with `535` | The user or password is refused. Use an application password if your provider requires one. |
| `smtp mail` | The server refuses the **From** address. Most providers only let an account send as itself, or as its own aliases. |
| `smtp rcpt` | The server refuses the recipient, often because the address does not exist. |
| `invalid ... address` | An address in **To** or **Cc** is not valid. Fix it and retry. |

If a reply is accepted but the customer never gets it, the problem is on the mail side: look in their spam folder, and check the SPF, DKIM and DMARC records of your sending domain with your mail provider.

## Search does not find anything {#search-does-not-find-anything}

First check how you search. Word search matches whole words, as a phrase, in order: `pass` does not find `password`. See [Searching](./search). A case number such as `1042` and an address fragment containing `@` always work.

If **no word search works at all**, look at the log of the last start for:

```
ticket search index not built; search is unavailable
```

At start-up, Helpdesk repairs stored text that MongoDB cannot index (text that is not valid UTF-8), and records that it has finished. If the repair could not finish, it runs again at the next start, so restart once and read the log again. If the message comes back, keep the log lines around it, and the MongoDB version, and open an issue.

## The case list looks wrong

- A case you cannot see belongs to a mailbox you do not have. Ask an admin to check your [mailboxes](./users).
- Closed and parked cases are hidden by the default filter. Pick a status, or search. See [The case list](./cases).
- A new case does not appear for a while. It appears at the next poll. An admin can fetch from the refresh button.

## Still stuck?

Check the [known limits](./known-limits), and if it does not explain what you see, open an issue at <https://github.com/ybizeul/helpdesk/issues> with the relevant lines of the log. Remove passwords and customer addresses first.
