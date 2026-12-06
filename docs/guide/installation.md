# Installation

Helpdesk needs two things: the Helpdesk server, and a MongoDB database. The easiest way to run the server is the official image, `ghcr.io/ybizeul/helpdesk`. It contains the API and the web app in a single binary, so you do not need to build anything.

::: tip MongoDB version
The project runs its development and screenshot databases on `mongo:7`, so that is the version to start with.
:::

## Run with Docker

Start MongoDB, then Helpdesk, on a shared network:

```sh
docker network create helpdesk

docker run -d --name helpdesk-mongo --network helpdesk \
  -v helpdesk-mongo:/data/db \
  mongo:7

docker run -d --name helpdesk --network helpdesk -p 8080:8080 \
  -e MONGO_URI=mongodb://helpdesk-mongo:27017 \
  -e JWT_SECRET="$(openssl rand -hex 32)" \
  -e INIT_PASSWORD=change-me \
  ghcr.io/ybizeul/helpdesk:latest
```

Open <http://localhost:8080> and sign in with `admin@localhost` and the password you set in `INIT_PASSWORD`.

::: warning Set INIT_PASSWORD on the first start
On the very first start, Helpdesk creates the user `admin@localhost`. If `INIT_PASSWORD` is not set, a random password is generated and **it is not written to the logs**, so you would have no way to sign in. Set `INIT_PASSWORD` the first time.

While `INIT_PASSWORD` is set, it also resets the password of the first admin on **every** start. Once you can sign in, change your password in your [profile](./profile) and remove `INIT_PASSWORD` from the container's settings.
:::

## Run with Docker Compose

```yaml
services:
  helpdesk:
    image: ghcr.io/ybizeul/helpdesk:latest
    ports:
      - "8080:8080"
    environment:
      MONGO_URI: mongodb://mongo:27017
      MONGO_DB: helpdesk
      JWT_SECRET: "<a long random string>"
      INIT_PASSWORD: change-me
    depends_on:
      - mongo
    restart: unless-stopped

  mongo:
    image: mongo:7
    volumes:
      - mongo-data:/data/db
    restart: unless-stopped

volumes:
  mongo-data:
```

`restart: unless-stopped` matters here. Helpdesk gives up and exits if it cannot reach MongoDB within 10 seconds of starting, and the restart policy brings it back once the database is ready.

::: tip Set JWT_SECRET
Without `JWT_SECRET`, a random key is generated on every start, and everyone is signed out after each restart. Generate a value with `openssl rand -hex 32` and keep it.
:::

## Run from a release binary

Tagged releases publish archives for Linux, macOS and Windows on both `amd64` and `arm64`, named `helpdesk_<os>_<arch>` (`.tar.gz`, or `.zip` on Windows). Download one from the GitHub releases page, point it at a MongoDB, and start it:

```sh
MONGO_URI=mongodb://localhost:27017 \
JWT_SECRET="$(openssl rand -hex 32)" \
INIT_PASSWORD=change-me \
./helpdesk
```

The web app is embedded in the binary. There is nothing else to install.

## Choosing a version

The container image is published to the GitHub container registry by the repository's `Release` workflow:

| Tag | Contents |
| --- | --- |
| `latest` | The most recent build of the `main` branch. It changes with every merge. |
| `v1.2.0` and other `v*` tags | The build for a release tag. Use it to stay on one version. |
| `dev` | A snapshot build of any other branch. For testing only. |

The published image is for `linux/amd64`. For a server you do not want to change without warning, pin a release tag and update it deliberately. Back up first (see [Backups](./backups)).

## Run from source

If you want to change Helpdesk itself, see the [development guide](../development).

## What happens at startup

Each time the server starts, it connects to MongoDB, makes sure the ticket counter exists, repairs a few kinds of stored data, creates its indexes, makes sure an admin exists, and applies one-time migrations. Only then does it start serving, and begin polling mailboxes. The server does not answer until these steps are over, and one of them reads the stored original email of every message, so **the start gets slower as the database grows**. See [Architecture](../architecture#startup) for the list.

## Next

- [First steps](./first-steps)
- [Deployment behind a reverse proxy, health probes, upgrading](./deployment)
- [All configuration variables](../configuration)
