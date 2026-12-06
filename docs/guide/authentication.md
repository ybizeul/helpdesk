# Sign-in, OIDC and passkeys

Helpdesk offers three ways to sign in, which can be used side by side:

| Method | For |
| --- | --- |
| **Email and password** | Local accounts that an admin creates. |
| **Single sign-on (OIDC)** | Teams with an identity provider such as Keycloak, Authentik, Entra ID, Okta or Google. Role and mailboxes can follow group membership. |
| **Passkeys** | Fingerprint, face or device PIN, registered by each person in their profile. |

## Sessions

After signing in, the browser receives a signed session token that lasts **24 hours**. It is kept in the browser's local storage and sent with every request. When it expires, the next request returns you to the sign-in page. There is no silent renewal.

The token is signed with `JWT_SECRET`. If you do not set it, a new random secret is made on every start, and everyone is signed out whenever the server restarts. Set it. Changing it signs everybody out, which is also the way to end all sessions at once.

The token carries the user's role, so a change of role, or the deletion of an account, only applies when that person's current session ends. See [Users and access](./users#editing-and-deleting).

## Email and password

Local accounts are created by admins in **Users**. A person can change their own password in their [profile](./profile). Passwords must be at least 8 characters when changed there, and are stored as Argon2id hashes.

### Protection against guessing

After **8 failed attempts** within 15 minutes for the same email address from the same network address, further attempts are refused for 15 minutes with `429 RATE_LIMITED`, and the sign-in page shows **too many login attempts, please try again later**. A successful sign-in clears the count. The counters live in memory, so they reset when the server restarts.

The network address is the address of the connection. Only when the connection comes from a proxy listed in [`TRUSTED_PROXIES`](../configuration#environment-variables) (by default, a proxy on the same host) does Helpdesk read `X-Forwarded-For`: it takes the last entry that is not a trusted proxy, or else `X-Real-IP`. A client that sends these headers itself cannot choose its address. If your proxy runs on another machine or in another container, add its address to `TRUSTED_PROXIES`, or every client appears to come from the proxy.

## Single sign-on with OIDC {#oidc}

Helpdesk works with any provider that supports OpenID Connect discovery and the authorization code flow.

### 1. Register Helpdesk with your provider

Create an OIDC client in your identity provider, with the **redirect URI**:

```
https://helpdesk.example.com/api/v1/auth/oidc/callback
```

Replace the host with the address people use. The same address is shown, computed from your browser's address, as **Callback URL** in **Settings → Global → OIDC**, so you can copy it from there.

Helpdesk builds this address from each request, using the `Host` header, and `X-Forwarded-Proto` for the scheme. Helpdesk itself serves plain HTTP, so behind a reverse proxy that handles HTTPS, the proxy must pass both `Host` and `X-Forwarded-Proto: https`. Without `X-Forwarded-Proto`, the address is built with `http`, and the provider rejects a redirect URI that does not match what you registered.

Note down the **client ID** and **client secret**.

### 2. Configure Helpdesk

Open **Settings → Global → OIDC**.

| Field | Meaning |
| --- | --- |
| **Enable OIDC login** | Shows **Sign in with OIDC** on the sign-in page. Needs the endpoint and client ID below. |
| **Disable Local Login** | See [Disabling password sign-in](#disable-local-login). Available once OIDC is on. |
| **OIDC Endpoint** | The issuer address, such as `https://idp.example.com/realms/main`, or the full `.well-known/openid-configuration` address. |
| **Client ID**, **Client Secret** | From your provider. |
| **Admin Group Name** | Members of this group become admins. See [Groups](#groups). |
| **Callback URL** | Read only. The address to register. |

Press **Save Authentication Settings**.

Helpdesk asks the provider for the scopes `openid`, `profile`, `email` and `groups`. The provider must return an **`email`** claim: without one, sign-in fails with **oidc account does not provide an email claim**. Accounts are matched by email, so when the provider sends `email_verified: false`, sign-in is refused with **the identity provider reports this email address as not verified**. A provider that does not send `email_verified` at all is accepted; make sure it does not let people choose an email address they do not own. The name shown in Helpdesk comes from the `name` claim, then `preferred_username`, then the email.

### 3. Sign in

The sign-in page now has a **Sign in with OIDC** button. After the provider confirms who you are, Helpdesk:

1. looks for an account with **the same email**, and signs into it. A local account with that address is simply linked, so people keep their cases and ownership,
2. otherwise **creates an account** for them, with a random password that nobody knows,
3. sets the role and the mailboxes from the groups,
4. opens a session and lands on the page they came for.

### Groups {#groups}

For role and mailbox mapping, the provider must send a **`groups`** claim that lists group names. Many providers need a setting to include it, for example a "groups" mapper or scope. Names are compared without regard to case.

| Setting | Effect |
| --- | --- |
| **Admin Group Name** | If the person's groups contain this name, their role is **Admin**. Otherwise it is **User**. This is decided **at every sign-in**, so adding or removing someone from the group changes their role at their next sign-in. |
| **OIDC Group** on a [mailbox](./mailboxes#access) | If the person's groups contain this name, the mailbox is added to their account. This only **adds** mailboxes. It never removes one, including the ones you gave by hand. |

::: danger Set Admin Group Name before admins sign in with SSO
Every OIDC sign-in sets the role again. When **Admin Group Name** is empty, that role is always **User**. An existing admin whose email matches an OIDC account is **demoted** the first time they sign in with SSO. Fill in **Admin Group Name** before anyone with an admin account signs in that way, and keep a local admin that does not depend on SSO.
:::

Set `DEBUG=1` on the server to write the groups the provider returned to the log. It is the quickest way to see why someone did not get the role or mailbox you expected.

### Disabling password sign-in {#disable-local-login}

**Disable Local Login** sends everybody who opens the sign-in page straight to the identity provider ("Redirecting to your corporate authentication"), and makes the password sign-in return `LOCAL_LOGIN_DISABLED`. It can only be on while OIDC is on and configured.

- It only concerns **passwords**. Passkeys that people registered keep working.
- Sign-out leads back to the sign-in page, which sends you to the provider again. If you are still signed in there, you will be signed in again at once.
- If your provider is down or misconfigured, nobody can sign in with a password. To turn the option off from the database:

```js
db.settings.updateOne({ _id: "global" }, { $set: { "auth.disable_local_login": false } })
```

Run this in `mongosh`, against the Helpdesk database.

### Limits to know about

- The state of a sign-in in progress is kept in the memory of the server for 10 minutes. Run **one** Helpdesk process, or the callback may land on a server that does not know about it.
- Signing out of Helpdesk does not sign you out of the provider.

## Passkeys {#passkeys}

A passkey is a credential kept by your device or password manager, unlocked with a fingerprint, a face or a PIN. Passkeys cannot be phished, and nothing secret is stored in Helpdesk.

- Each person registers their own, in **Profile → Account → Passkeys**. See [Your profile](./profile#passkeys).
- On the sign-in page, **Sign in with passkey** needs no email address. The device offers the passkeys it has for this site.
- The button is shown when the browser supports passkeys.

Passkeys depend on the address you use to open Helpdesk:

- The relying party is the **host name** of the address in the browser, without the port. The origin must match exactly, scheme and port included. Passkeys registered on `helpdesk.example.com` do not work on another host name. If you change the domain, people register their passkeys again.
- Browsers only allow passkeys on **HTTPS**, or on `localhost`.
- Behind a reverse proxy, send `X-Forwarded-Proto: https`. Without it, Helpdesk believes it is on `http`, and sign-in fails with **passkey authentication failed**.

An admin does not manage other people's passkeys. Each person removes theirs from their own profile.

## Next

- [Users and access](./users)
- [Mailboxes](./mailboxes#access)
- [Troubleshooting](./troubleshooting#i-cannot-sign-in)
