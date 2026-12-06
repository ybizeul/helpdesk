# Users and access

Admins manage accounts in **Users**, in the left menu.

![The Users page](../screenshots/05-users.png)

## Roles

There are two roles. In the interface, the second one is called **User**. In the API and the database it is `agent`.

| Role | Can do |
| --- | --- |
| **User** (`agent`) | Work the cases of the mailboxes they were given: read, reply, add private notes, change status, take unowned cases, merge cases, create cases, use the bulk actions other than Delete. Change their own profile and notifications. |
| **Admin** (`admin`) | Everything a user can, in **every** mailbox, plus: the **Users** and **Settings** pages, assigning any owner to a case, deleting cases, fetching mail on demand, and seeing the mailbox credentials. |

A user with **no mailbox** sees an empty dashboard and no cases. Give them at least one.

## Adding a user

1. Press **Add user**.
2. Fill in:

| Field | Notes |
| --- | --- |
| **Name** | Shown on avatars and in owner menus. |
| **Email** | Required, and unique. It is also the sign-in name. Use the same spelling every time: it must match exactly. |
| **Role** | **Admin** or **User**. |
| **Password** | Required for a new user. Share it with them, and ask them to change it in their [profile](./profile). |
| **Mailboxes** | For a **User**, tick the mailboxes they may see. An admin sees every mailbox, so the list is hidden for admins. |

3. Press **Save**.

::: warning Give mailboxes in a second step
The server does not keep the mailboxes ticked in the **Add user** form: a new account is created with **no mailbox**. After creating a **User**, open the account with the pencil button, tick its mailboxes, and save again. Until then, the person sees an empty dashboard.
:::

Passwords are stored as Argon2id hashes. Nobody, administrators included, can read a password back.

## Editing and deleting

The pencil button edits a user. Leave the password empty to keep it, or type a new one to replace it. Change the **Role** or the ticked **Mailboxes** as needed.

The trash button deletes a user, after a confirmation.

- The **last admin cannot be deleted**, so the button is greyed out for them.
- Cases the user owned are no longer owned by anyone. Their status does not change. See [Owners](./ownership#owners).

::: warning Changes take effect when the session ends
When someone signs in, they receive a session that lasts **24 hours** and carries their role. Changing a role, or deleting an account, does not cut a session that is already open: it applies when it ends, at most 24 hours later. Changes to the ticked **Mailboxes** of a **User** apply immediately.

To end every session at once, change `JWT_SECRET` and restart. See [Configuration](../configuration).
:::

## The first admin

The first admin, `admin@localhost`, is created on the first start. If `INIT_PASSWORD` is set, it is that account's password. While it stays set, it is applied to the first admin account **on every start**, so remove it once you can sign in. See [Installation](./installation#run-with-docker).

You can rename the account, change its email, or add other admins. Keep at least one admin, since Helpdesk refuses to delete the last one.

## Accounts created by single sign-on

When someone signs in with OIDC for the first time, Helpdesk creates their account for them, with a role and mailboxes taken from their groups. These accounts appear in this list like any other. See [Sign-in, OIDC and passkeys](./authentication).

## Next

- [Sign-in, OIDC and passkeys](./authentication)
- [Mailboxes](./mailboxes)
- [Your profile](./profile)
