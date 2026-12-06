# Development

How to run Helpdesk from source, change it, and ship it.

## Prerequisites

- **Go**, in the version of `backend/go.mod`.
- **Node.js** 22 and npm.
- **Docker**, for a local MongoDB.
- [**mise**](https://mise.jdx.dev), which runs the project's tasks.

## Run it locally

```sh
cp .env.example .env     # then adjust it
mise mongo               # MongoDB in Docker, data in ./local/mongo
mise dev                 # backend and frontend together
```

Or each one in a terminal of its own: `mise back` and `mise front`.

- The web app runs on <http://localhost:5173>, with hot reload. Vite proxies `/api` to the backend.
- The backend runs on <http://localhost:8080>. It loads `.env` first.

Sign in with `admin@localhost`, and the `INIT_PASSWORD` of your `.env`. See [Configuration](./configuration).

## Tasks

| Command | What it does |
| --- | --- |
| `mise mongo` | Runs MongoDB 7 in Docker on port 27017. |
| `mise back` | Runs the Go backend, with the variables of `.env`. |
| `mise front` | Runs the Vite dev server. |
| `mise dev` | Runs the two above. |
| `mise build-frontend` | Builds the web app into `backend/cmd/helpdesk/dist`, where `go:embed` picks it up. |
| `mise update-screenshots` | Regenerates the screenshots with demo data. |
| `mise release-snapshot` | A local GoReleaser build that does not publish. |
| `mise release` | Builds and publishes with GoReleaser. CI does this for tags. |

Frontend commands, from `frontend/`:

```sh
npm run dev       # Vite dev server
npm run build     # type check, then production build
npm run lint      # ESLint
```

Backend commands, from `backend/`:

```sh
go build ./...
go vet ./...
go test ./...
```

## Layout

```text
backend/
  cmd/helpdesk/       entry point, start-up steps, poller, embedded web app
  cmd/mockseed/       seeds demo data for screenshots
  internal/api/       HTTP handlers, sign-in, OIDC, WebAuthn
  internal/store/     MongoDB access, indexes, migrations
  internal/models/    shared types
  internal/email/     IMAP, MIME, SMTP
  internal/notify/    Pushover and email notifications
  internal/hupload/   Hupload client
  internal/textutil/  UTF-8 repair
frontend/
  src/pages/          Dashboard, case list, case detail, users, settings, sign-in
  src/components/     Navbar, reply editor, new-case window, profile window
  src/api/client.ts   the API client
  scripts/            screenshot capture
docs/                 this site
scripts/              update-screenshots.sh
```

See [Architecture](./architecture) for how the parts work together.

## Conventions

- The backend uses only the standard library's `net/http`. A new route goes in `internal/api/router.go`, and its handler next to the others.
- Every MongoDB operation is a method on `*store.DB`, or is made through its collection getters.
- Handlers answer errors with `writeError(w, status, "CODE", "message")`, which gives the [error format](./api#errors) of the API. Routes for admins check `requireAdmin`, and routes about a case check `requireTicketAccess`.
- Types shared between layers go in `internal/models`, with `bson` and `json` tags.

## Screenshots

`mise update-screenshots` starts a separate MongoDB on port 27018, seeds demo mailboxes (ACME and Marvelous), starts the backend on port 18081, signs in as an admin, captures the pages, then copies the images to `frontend/screenshots` and `docs/screenshots`. Commit both.

## This documentation

The site is built with [VitePress](https://vitepress.dev) from the `docs/` folder.

```sh
cd docs
npm install
npm run dev        # live preview on http://localhost:5173
npm run build      # the static site, in .vitepress/dist
npm run preview    # serve that build
```

Pages are Markdown files. The menus are in `docs/.vitepress/config.mts`, and the colours in `docs/.vitepress/theme/custom.css`. The build fails on a broken link between pages, which keeps the pages in step with each other.

### Publishing

The `Docs` workflow builds the site for every pull request that touches `docs/`, and publishes it to GitHub Pages when the change reaches `main`. Once, enable it in the repository's **Settings → Pages**, with the source **GitHub Actions**. The site is then at `https://<owner>.github.io/helpdesk/`.

The base path comes from the `DOCS_BASE` variable. It is `/helpdesk/` on GitHub Pages and `/` otherwise. For a custom domain, set `DOCS_BASE=/` in the workflow.

## Releases {#releases}

The `Release` workflow runs on every push, and on merged pull requests to `main`.

| Event | Result |
| --- | --- |
| A tag `v*` | GoReleaser publishes a GitHub release with the archives, and the image `ghcr.io/<owner>/helpdesk:<tag>`. |
| `main` | Image tagged `latest`. |
| Any other branch | Image tagged `dev`. |

GoReleaser first builds the frontend, copies it into `backend/cmd/helpdesk/dist`, then builds the binaries for Linux, macOS and Windows, `amd64` and `arm64`, with `CGO_ENABLED=0`. The Docker image is an Alpine image with the binary, for `linux/amd64`.

To release, tag the commit and push the tag:

```sh
git tag v1.2.0
git push origin v1.2.0
```
