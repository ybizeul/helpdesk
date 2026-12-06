# Deploying in production

[Installation](./installation) gets Helpdesk running. This page covers what to add before real people depend on it: HTTPS behind a reverse proxy, health checks, upgrades and what to keep in mind about running more than one copy.

## One process, one port

Helpdesk is a single process that serves the web app and the API on the same port, `8080` by default (`LISTEN_ADDR`). It speaks plain HTTP. For HTTPS, put a reverse proxy in front of it.

The same process also polls your mailboxes, in the background, and sends the replies. There is nothing else to deploy next to it besides MongoDB.

## Run it behind a reverse proxy

Several features depend on knowing the address that people really use, so the proxy must pass it on:

| Header | Why Helpdesk needs it |
| --- | --- |
| `Host` | Builds the single sign-on callback address, and the passkey origin. |
| `X-Forwarded-Proto` | `https`, so that the same addresses are built with `https`. |
| `X-Forwarded-For` | Identifies the client for the [sign-in rate limit](./authentication#protection-against-guessing). Only read from proxies listed in [`TRUSTED_PROXIES`](../configuration#environment-variables), which by default means a proxy on the same host. If your proxy runs in another container or on another machine, add its address there. |

### nginx

```nginx
server {
    listen 443 ssl http2;
    server_name helpdesk.example.com;

    # ssl_certificate and ssl_certificate_key go here

    location / {
        proxy_pass http://127.0.0.1:8080;
        proxy_set_header Host              $host;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_set_header X-Forwarded-For   $remote_addr;
    }
}
```

### Caddy

```text
helpdesk.example.com {
    reverse_proxy 127.0.0.1:8080
}
```

Caddy sends `Host`, `X-Forwarded-Proto` and `X-Forwarded-For` by itself.

::: warning Why HTTPS is not optional
Two features only work in a secure context: [passkeys](./authentication#passkeys), and the [desktop notifications](./notifications) of the browser. Sessions also travel as a token on every request, so serve Helpdesk over HTTPS as soon as it leaves your laptop.
:::

## Health checks {#health}

The API code defines `/livez` and `/readyz` (the second one pings MongoDB), but in the single binary only paths starting with `/api/` reach the API. Every other path, including these two, is answered by the web app with a `200`. Today they always succeed, and say nothing about MongoDB. Do not rely on `/readyz` for readiness.

What you can use:

- **Liveness**: `GET /` or `GET /api/v1/settings/general/public`. It needs no sign-in, and answers as long as the process is running.
- **Readiness**: the same call, with a short timeout. With MongoDB unreachable, the call is slow to answer instead of failing quickly, so a probe with a timeout of a few seconds does fail.

## Kubernetes

A minimal example. It keeps a single replica and replaces the pod instead of running two at once.

```yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: helpdesk
spec:
  replicas: 1
  strategy:
    type: Recreate
  selector:
    matchLabels: { app: helpdesk }
  template:
    metadata:
      labels: { app: helpdesk }
    spec:
      containers:
        - name: helpdesk
          image: ghcr.io/ybizeul/helpdesk:<release tag>   # pin a release tag
          ports:
            - containerPort: 8080
          env:
            - name: MONGO_URI
              valueFrom: { secretKeyRef: { name: helpdesk, key: mongo-uri } }
            - name: JWT_SECRET
              valueFrom: { secretKeyRef: { name: helpdesk, key: jwt-secret } }
          readinessProbe:
            httpGet: { path: /api/v1/settings/general/public, port: 8080 }
            timeoutSeconds: 5
          livenessProbe:
            httpGet: { path: /api/v1/settings/general/public, port: 8080 }
            initialDelaySeconds: 30
```

Give the probes some room. Helpdesk does not listen until its start-up steps are over, which can take a little longer on a large database. Use a `startupProbe`, or a short `initialDelaySeconds`. See [Architecture](../architecture#startup).

## Run a single instance

Run **one** Helpdesk process per database:

- Sign-in state for single sign-on and for passkeys, and the rate-limit counters, are kept in the memory of the process. With two copies behind a load balancer, a sign-in can finish on a copy that never saw it begin.
- Every copy polls the mailboxes. Two pollers just do the same work twice.

For availability, rely on your orchestrator restarting the one process quickly. The server drains in-flight requests for up to 10 seconds when it receives `SIGTERM`.

## Upgrading

1. [Back up](./backups) the database.
2. Pull the new image, or replace the binary.
3. Restart.

Data migrations run automatically at start-up and change the stored data. An older version may not understand the result, so to go back, **restore the backup** you took in step 1 instead of only starting the old image.

If you track `latest`, remember that it follows the `main` branch. For a production server, pin a release tag and move it on purpose. See [Choosing a version](./installation#choosing-a-version).

## Next

- [Backups](./backups)
- [Configuration reference](../configuration)
- [Troubleshooting](./troubleshooting)
