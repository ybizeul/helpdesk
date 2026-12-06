---
layout: home
title: Helpdesk
titleTemplate: Documentation

hero:
  name: Helpdesk
  text: Email-first customer support
  tagline: Emails become cases, your team works them together in a shared workspace, and customers just keep using email. No portal, no accounts for them.
  image:
    src: /logo.svg
    alt: Helpdesk
  actions:
    - theme: brand
      text: Get started
      link: /guide/installation
    - theme: alt
      text: What is Helpdesk?
      link: /guide/introduction
    - theme: alt
      text: View on GitHub
      link: https://github.com/ybizeul/helpdesk

features:
  - icon: 📬
    title: Email to case
    details: Each mailbox is polled over IMAP. New mail opens a case, and replies are matched to the right one with thread headers, the subject, or a [#1234] tag.
    link: /guide/email-to-case
    linkText: How email becomes a case
  - icon: 📋
    title: A shared case list
    details: Everyone sees the same list, with unread cases in bold, a message count, the owner, and a status. Filter by status, search, and act on many cases at once.
    link: /guide/cases
    linkText: The case list
  - icon: ✉️
    title: Replies and private notes
    details: Answer from a rich-text editor, send by SMTP with correct threading, or leave a private note that never leaves the helpdesk. Failed sends can be retried.
    link: /guide/replying
    linkText: Replying and private notes
  - icon: 🙋
    title: Owners and statuses
    details: Claim a case, or let an admin assign it. Five statuses show where each case stands, and a customer reply puts a case back in front of the team.
    link: /guide/ownership
    linkText: Owners, statuses and merging
  - icon: 🔎
    title: Search
    details: Find a case by number, requester address, or any words in the subject, tags and message bodies. Search includes closed cases.
    link: /guide/search
    linkText: Searching
  - icon: 🏷️
    title: Several mailboxes
    details: Run several brands or teams in one instance. Each mailbox has its own IMAP and SMTP settings, signature, and set of people who can see it.
    link: /guide/mailboxes
    linkText: Mailboxes
  - icon: 🔔
    title: Notifications
    details: Browser notifications, Pushover on your phone, or email, for new cases and for replies on your own cases.
    link: /guide/notifications
    linkText: Notifications
  - icon: 🔐
    title: OIDC and passkeys
    details: Local accounts, single sign-on with any OpenID Connect provider with group-to-role and group-to-mailbox mapping, and WebAuthn passkeys.
    link: /guide/authentication
    linkText: Sign-in, OIDC and passkeys
  - icon: 📎
    title: Customer uploads with Hupload
    details: Insert an upload link in a reply, and see the files your customer sent right inside the case.
    link: /guide/hupload
    linkText: Customer file uploads
  - icon: 🐳
    title: One binary, one database
    details: A single Go process serves the API and the web app. MongoDB holds everything. Run it from a container image or a release binary.
    link: /guide/deployment
    linkText: Deployment
---

## Quick start

```sh
docker network create helpdesk
docker run -d --name helpdesk-mongo --network helpdesk -v helpdesk-mongo:/data/db mongo:7

docker run -d --name helpdesk --network helpdesk -p 8080:8080 \
  -e MONGO_URI=mongodb://helpdesk-mongo:27017 \
  -e JWT_SECRET="$(openssl rand -hex 32)" \
  -e INIT_PASSWORD=change-me \
  ghcr.io/ybizeul/helpdesk:latest
```

Open <http://localhost:8080> and sign in with `admin@localhost` and the password you set. Then [create a mailbox](/guide/mailboxes) to start receiving cases. The [installation guide](/guide/installation) covers the rest.

![A mailbox's case list with the selected case open below it](./screenshots/03-acme-ticket-detail.png)
