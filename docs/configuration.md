# Configuration

Helpdesk has two kinds of settings. A handful of **environment variables** say how the server starts and where the database is. Everything else, from mailboxes to single sign-on, is configured in the web app and stored in MongoDB, so it follows your database and your [backups](./guide/backups).

## Environment variables

| Variable | Default | Meaning |
| --- | --- | --- |
| `MONGO_URI` | `mongodb://localhost:27017` | MongoDB connection string. Add the credentials, replica set and options here. |
| `MONGO_DB` | `helpdesk` | Name of the database. Use another one to run several instances on a single MongoDB. |
| `LISTEN_ADDR` | `:8080` | Address and port the server listens on. |
| `JWT_SECRET` | random at each start | Key that signs session tokens. **Set it**, to keep people signed in across restarts. Changing it signs everybody out. |
| `INIT_PASSWORD` | none | Password of the first admin. Used when the first admin is created, and, while it stays set, **applied again at every start**. Remove it once you can sign in. See [Installation](./guide/installation#run-with-docker). |
| `TRUSTED_PROXIES` | `127.0.0.0/8,::1` | Comma-separated addresses or CIDR ranges of the reverse proxies whose `X-Forwarded-For` and `X-Real-IP` headers are believed, for the [sign-in rate limit](./guide/authentication#protection-against-guessing). Set it when the proxy is not on the same host, for example to the Docker network of the proxy container. An empty value trusts no proxy. |
| `DEBUG` | none | Any value turns it on. Logs the groups sent by the OIDC provider. Do not leave it on in production. |

The server reads nothing else from the environment: there are no variables for mail, single sign-on or notifications.

```sh
MONGO_URI=mongodb://helpdesk:secret@mongo.example.com:27017/?authSource=admin
MONGO_DB=helpdesk
LISTEN_ADDR=:8080
JWT_SECRET=0c1f5e...a long random string
```

### Secrets

Keep `JWT_SECRET`, `MONGO_URI` (with its password) and `INIT_PASSWORD` in your secret manager, or in the orchestrator's secrets, not in an image or a repository.

## Settings in the web app

Admins configure Helpdesk in **Settings**. The top part, **Global**, has tabs. Mailboxes are below.

### Global

| Tab | What it holds | More |
| --- | --- | --- |
| **General** | **Site name**, shown in the top bar and on the sign-in page. **Website URL**, the public address of Helpdesk, used for links in notifications. | [First steps](./guide/first-steps) |
| **Notifications** | **Pushover API token**: the application token for all users. | [Notifications](./guide/notifications#pushover) |
| **OIDC** | Single sign-on: endpoint, client id and secret, **Admin Group Name**, and the option to turn off password sign-in. Shows the **Callback URL**. | [Sign-in, OIDC and passkeys](./guide/authentication) |
| **Hupload** | Website URL, API key and share message. | [Hupload](./guide/hupload) |
| **Retention** | Whether closed cases are deleted, and after how many days. Off by default. | [Case retention](./guide/retention) |
| **Tools** | **Re-parse all emails**: reads the stored original emails of all cases again, and rebuilds their text, HTML, attachments and thread topic. Not done at start. | |

### Mailboxes

One tab per mailbox, with these parts:

| Part | What it holds |
| --- | --- |
| **Email** | Name, slug, enabled, IMAP, SMTP, the Sent and Deleted folders, and the poll interval. |
| **Signature** | The signature added to replies. |
| **Access** | The OIDC group that grants the mailbox. |

See [Mailboxes](./guide/mailboxes) for every field.

### Per user

Each person sets, in their [profile](./guide/profile): the picture, the password, passkeys, the date and time locale, and their notifications (desktop, Pushover and email).

## Defaults worth knowing

| Setting | Default |
| --- | --- |
| Poll interval | 60 seconds. With several mailboxes, the smallest one applies to all. |
| Session length | 24 hours. Not configurable. |
| Sign-in rate limit | 8 failures in 15 minutes, then 15 minutes of blocking. Not configurable. |
| First case number | `#1000`. |
| IMAP connection retries | Up to 3, for temporary errors only. |
| Request timeouts | 15 seconds to read a request or write a response. |

## The `.env` file

For development, `mise` loads a `.env` file at the root of the repository before it starts the backend. There is a `.env.example` to copy. The container image does not read a `.env` file: pass the variables to the container. See [Development](./development).
