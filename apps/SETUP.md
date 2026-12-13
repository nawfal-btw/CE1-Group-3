# Development setup

## 1. Prerequisites

- Docker with Linux containers and recent Docker Compose (`!reset` and `!override` support).
- Tailscale installed and connected to the team tailnet (MagicDNS and HTTPS enabled).
- A browser with passkey support.

## 2. Clone and configure

```sh
git clone --branch salekin https://github.com/nawfal-btw/CE1-Group-3.git
cd CE1-Group-3/apps
umask 077
cp .env.example .env
chmod 600 .env
```

On Windows, copy the file using your editor and restrict its permissions instead.

Edit `.env`:

- `COMPOSE_PROJECT_NAME`: unique project name, e.g. `ce1-alice`.
- `APP_TS_HOSTNAME`: unused application node name, e.g. `ce1-alice-app`.
- `KEYCLOAK_TS_HOSTNAME`: unused Keycloak node name, e.g. `ce1-alice-idp`.
- `TAILNET_DOMAIN`: your team's actual tailnet domain.
- Replace all ten password/client-secret placeholders with different random values.

Generate each password or client secret separately:

```sh
docker run --rm node:24.11.1-bookworm-slim node -p "require('node:crypto').randomBytes(32).toString('hex')"
```

Generate `BROWSER_TOKEN_ENCRYPTION_KEY` separately:

```sh
docker run --rm node:24.11.1-bookworm-slim node -p "require('node:crypto').randomBytes(32).toString('base64')"
```

Keep the remaining defaults. Keep `.env` private and unchanged across restarts; it defines your independent environment and credentials.

## 3. Register Tailscale nodes

Confirm both node names are unused in Tailscale Machines and Services. The tailnet administrator must have applied the reusable development policy in `apps/README.md`.

```sh
docker compose config --quiet
docker compose up -d --no-deps app-tailscale keycloak-tailscale
docker compose exec app-tailscale tailscale --socket=/localapi/tailscaled.sock login
docker compose exec keycloak-tailscale tailscale login
```

Open both private registration links. Ask the administrator to assign:

- Application node: `tag:ce1-compose-app`
- Keycloak node: `tag:ce1-compose-idp`

Verify the assigned DNS names match `.env`. These nodes provide private HTTPS and vehicle identity verification.

## 4. Initialize and start

Run once for fresh, empty databases:

```sh
docker compose up -d --wait postgres keycloak-postgres
docker compose run --rm --no-deps migrate
docker compose run --rm --no-deps seed
docker compose up -d
docker compose ps
```

This creates the database schema, sample records and initial accounts. Wait for services to become healthy.

## 5. Set up passkeys

Open `https://<APP_TS_HOSTNAME>.<TAILNET_DOMAIN>` using your configured values.

Select **Set up your passkey**, enter the username and corresponding password from `.env`, register a passkey, then select **Sign in with passkey**.

| Username | Password variable |
| --- | --- |
| `siteadmin` | `DEV_SITEADMIN_PASSWORD` |
| `dispatcher` | `DEV_DISPATCHER_PASSWORD` |
| `calltaker` | `DEV_CALLTAKER_PASSWORD` |
| `responder` | `DEV_RESPONDER_PASSWORD` |

## 6. Test vehicle authentication

1. On the intended vehicle device, run `tailscale status --json` and copy `Self.ID`.
2. Sign in as `siteadmin` and create a Fire responder and Fire resource (the seeded responder belongs to EMS).
3. Set the resource's **Terminal stable node ID** to the copied ID.
4. Enroll the new responder's passkey and sign in from that device using a separate browser profile.
5. Claim the terminal. The dispatcher can request the resource for an incident; the responder can accept or reject it.

The node ID binds the resource to the actual Tailscale device.

## 7. Everyday development

Run from `apps`:

```sh
# Start
docker compose up -d

# Rebuild after Go or Svelte changes
docker compose up -d --build

# Stop
docker compose stop
```

Run `docker compose run --rm --no-deps migrate` when adding migrations. Never reseed populated databases, use `down -v`, or regenerate existing credentials/node state.
