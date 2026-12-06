# Receiving files with Hupload

Customers often have logs, screenshots or documents too large to send by email. Helpdesk integrates with [Hupload](https://github.com/ybizeul/hupload), a self-hosted file sharing service, to give each case its own **upload link**. You paste the link in a reply, the customer drops their files on it, and the files show up in the case.

The integration is optional. Without it, the buttons and panels described here do not appear.

## What you need

- A running Hupload server reachable from Helpdesk, and by your customers.
- An **API key** defined in the `auth.apiKeys` section of the Hupload configuration.

## Configure it

Open **Settings → Global → Hupload** (admin only).

| Field | Meaning |
| --- | --- |
| **Hupload website URL** | The base address of your Hupload site, for example `https://hupload.example.com`. |
| **API key** | An API key accepted by Hupload. |
| **Share message** | Optional Markdown text shown on the upload page of every share that Helpdesk creates, for example "Upload logs and screenshots relevant to this ticket." |

Press **Save Hupload Settings**.

The URL and the API key go together: set both, or leave both empty to turn the integration off. Saving only one is refused with **website_url and api_key must both be set or both be empty**.

## Ask a customer for files

1. Open the case and start a reply.
2. In the toolbar of the editor, press **Insert Hupload share URL**, the last button on the right.
3. A link to the share is inserted where your cursor is. Write your message around it and send the reply.

The first time, Helpdesk asks Hupload to create a share that accepts uploads, titled `Ticket #1042 Subject of the case`, with your share message. Hupload gives the share a name, and Helpdesk remembers it on the case.

A case has **one** share. Pressing the button again inserts the same link, so you can ask again later without creating a second share.

::: tip You already pasted a link?
If a message in the case already contains a link to your Hupload site, Helpdesk recognises it and adopts that share the next time you use the button, instead of making a new one.
:::

## See what was uploaded

As soon as a case has a share, a **Shared files** panel appears at the top of the case. It lists, for each file:

- the upload date,
- the file size,
- a download link.

**Open share** goes to the share page in Hupload, and the refresh button on the right of the panel loads the list again. The list is also loaded when you open the case. Customers' files stay in Hupload. Helpdesk only keeps the share's name and address with the case, and never copies the files.

## Troubleshooting

| Message | What to check |
| --- | --- |
| No Hupload button in the editor | Settings are empty or incomplete. The button appears after the next page load. |
| **Hupload error** with `hupload api 401` | The API key is wrong, or Hupload does not list it in `auth.apiKeys`. |
| **Hupload error** with `request failed` | Helpdesk cannot reach the Hupload address. It waits up to 15 seconds for each request. Check the URL from the server. |
| **Failed to load shared files** | Same as above, or the share was deleted from Hupload. |

## Next

- [Replying to customers](./replying)
- [Configuration reference](../configuration)
