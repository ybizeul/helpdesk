# Your profile

Click your avatar at the top right, and choose **Profile**. The window has three tabs: **Account**, **Preferences** and **Notifications**. **Logout** is in the same menu.

## Account

### Profile picture

Click your picture to choose an image file, or paste an image from the clipboard while the window is open. Helpdesk scales it down before saving it, and shows it next to your name on cases you own and in the avatar menu. Without a picture, your initials are shown.

A picture cannot be larger than 100 KB once stored.

### Change password

Enter your **current password**, then the **new password** twice, and press the button below. A new password must be at least **8 characters**.

::: info Accounts that sign in with OIDC
When you sign in with single sign-on, your identity provider owns your password. The password form here is for local accounts. See [Sign-in, OIDC and passkeys](./authentication).
:::

### Passkeys

A passkey lets you sign in with your fingerprint, your face or your device PIN instead of a password. This section appears when your browser supports passkeys.

1. Type a **Passkey name** that tells you which device it is, for example `MacBook Touch ID`.
2. Press **Register passkey**, and follow your device's prompt.
3. On the sign-in page, press **Sign in with passkey** instead of typing a password.

The list shows each passkey with its creation date. The trash button removes one. Register one passkey per device.

Passkeys are tied to the address you used when you registered them, so they only work on that address. If you move Helpdesk to another domain, register your passkeys again. See [Sign-in, OIDC and passkeys](./authentication#passkeys).

## Preferences

**Date & time locale** decides how dates and times are written in the app, and it is saved with your account, so it follows you from one browser to another. Pick **Browser default** to follow the browser, or one of: English (US), English (UK), French, German, Spanish, Italian, Portuguese (Brazil), Dutch, Polish, Russian, Swedish, Turkish, Japanese, Chinese (Simplified) and Korean. Press **Save** to apply.

This changes dates only. The interface itself is in English.

## Notifications

Desktop notifications, Pushover and email. See [Notifications](./notifications).

## Next

- [Notifications](./notifications)
- [Sign-in, OIDC and passkeys](./authentication)
