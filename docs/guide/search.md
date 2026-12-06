# Searching

The search box sits next to the **Cases** title. Type, and the list narrows to the matching cases after a short pause. Press `Esc` or the **×** to clear it.

Search covers the **mailbox you are looking at**. To search another mailbox, open it first.

## What you can search for

Helpdesk looks at what you typed and picks one of three kinds of search.

| You type | What is searched | Example |
| --- | --- | --- |
| A number, with or without `#` | The case with that number. | `1042` or `#1042` |
| Anything containing `@` | Requester addresses containing the text, ignoring case. A part of an address is enough. | `alice@`, `@example.com` |
| Anything else | The words in the subject, the requester's name and address, the tags, and the text of the messages. | `invoice pdf blank` |

### Word search

For the third kind, remember that:

- It is a **phrase search**. The words must appear together, in that order. `reset password` finds "Unable to reset password" but not "password reset".
- It matches **whole words**. `pass` does not find `password`.
- Case and accents are ignored.
- The **subject** counts the most, then the requester's address, the requester's name, the tags, and last the message bodies. The best matches come first, and the most recently updated first among equals.
- **Private notes** are searched too, since they are messages of the case.
- Only the plain-text version of each message is searched, not the HTML.

Number and address searches list the most recently updated cases first.

## Search includes closed and parked cases

Normally the list hides `closed` and `parked` cases. When you search, the list says **Includes closed and parked**, because you usually look for something old. If you pick a status in the **Status** filter, only cases with that status are searched.

## Limits

- A search returns at most **50 cases**. If you do not see the case you expect, make the search more specific.
- A search text is cut after **200 characters**.

::: info Search needs a database index
Word search relies on a text index that Helpdesk builds when it starts. If building it fails, for example because of stored text MongoDB cannot index, the error `ticket search index not built; search is unavailable` is written to the log, and word search does not work until you fix it. Number and address searches keep working. See [Troubleshooting](./troubleshooting#search-does-not-find-anything).
:::

## Next

- [The case list](./cases)
- [Owners, statuses and merging](./ownership)
