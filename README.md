# Biblique (https://biblique.xooshe.app)

Telegram Mini App for notes and checklists. Next.js UI (Xooshe light/dark) + Go API/bot.

## Layout

```
xoo/
  api/    # Go REST API + Telegram bot
  web/    # Next.js Mini App
```

## Prerequisites

- Go 1.22+
- Node 20+
- PostgreSQL 16+ (local or via `docker compose`)
- A Telegram bot token from [@BotFather](https://t.me/BotFather)
- HTTPS URL for the mini app (Telegram requires HTTPS for WebApp buttons) — use a tunnel in local dev

If Go module downloads return 403, route traffic through your local proxy:

```bash
export HTTP_PROXY=http://localhost:20171
export HTTPS_PROXY=http://localhost:20171
export GOPROXY=https://proxy.golang.org,direct
```

## Setup

```bash
cp .env.example .env
# edit BOT_TOKEN, WEBAPP_URL, DATABASE_URL, etc.

# Postgres (example: compose service only)
docker compose up -d postgres

# API
cd api
go run ./cmd/server
# or watch mode (reload on .go / .env changes):
go run ./cmd/watch

# Web (separate terminal)
cd web
# .env.local example:
#   NEXT_PUBLIC_API_URL=/backend
#   API_PROXY_TARGET=http://127.0.0.1:8080
#   NEXT_PUBLIC_DEV_MODE=true
npm install
npm run dev
# Web proxies /backend/* → Go API (restart Next after .env changes)
```

### Dev mode (no Telegram)

Set `DEV_MODE=true` for the API and `NEXT_PUBLIC_DEV_MODE=true` for the web app. The web app calls `POST /api/auth/dev` and gets a JWT for user `1`.

### Two API hosts (blackout-tolerant)

The same Go binary can run twice against **one Postgres** and the **same `AUTH_SECRET`**:

| Instance | Network | Env | Serves |
|----------|---------|-----|--------|
| **App API** | Restricted (no Telegram, next to the frontend) | `ENABLE_BOT=false` (`BOT_TOKEN` optional) | Notes, checklists, username/password login, JWT sessions |
| **Telegram API** | Can reach `api.telegram.org` | `ENABLE_BOT=true`, `BOT_TOKEN`, `WEBAPP_URL` | Bot polling, reminder DMs, `POST /api/auth/telegram` |

The web app uses two baked-in URLs:

- `NEXT_PUBLIC_API_URL` — app traffic (login/password, notes, checklists)
- `NEXT_PUBLIC_TELEGRAM_API_URL` — Mini App / widget / `tg_auth` link sign-in (falls back to `NEXT_PUBLIC_API_URL` if unset)

Telegram sign-in returns a JWT stored in the browser. After that, the restricted API only needs `AUTH_SECRET` to accept the session — so the app keeps working if Telegram (or the telegram API host) is unreachable. Username/password login never talks to the telegram instance.

Run only **one** telegram instance: Telegram allows a single `getUpdates` consumer, and both processes would otherwise compete for the bot.

Restricted host:

```bash
# .env: ENABLE_BOT=false, DATABASE_URL, AUTH_SECRET, CORS_ORIGIN
docker compose -f docker-compose.apps.yml up -d
```

Telegram host:

```bash
# .env: ENABLE_BOT=true, BOT_TOKEN, WEBAPP_URL, same DATABASE_URL + AUTH_SECRET + CORS_ORIGIN
docker compose -f docker-compose.telegram.yml up -d
```

Set GitHub Actions variable `NEXT_PUBLIC_TELEGRAM_API_URL` (web image bake) and optional secret `XOO_TELEGRAM_API_DEPLOY_ID` (second API deploy). Both API processes need `CORS_ORIGIN` equal to the web origin.

### Auth

1. **First login** must use Telegram (Mini App `initData` or Login Widget on the web URL).
2. After signing in, tap the **Biblique** brand → **Account** to set a backup **username + password**.
3. Later you can sign in with Telegram **or** that username/password (works if Telegram is down).

Set `AUTH_SECRET` (API) and, for the Login Widget, `NEXT_PUBLIC_BOT_USERNAME` (bot name without `@`). In BotFather, allow your web domain for Login Widget.

Sessions are JWTs (`Authorization: Bearer …`). The session cookie is host-specific, so with two API hosts the browser relies on the stored Bearer token. `Authorization: tma <initData>` still works on the telegram instance as a compatibility path.

### Bot

1. Create a bot with BotFather
2. Set `BOT_TOKEN` and `WEBAPP_URL` (https) in `.env`
3. `/start` the bot — use the menu or commands without opening the app:
   - `/notes` — browse & open notes
   - `/lists` — browse checklists; tap items to toggle
   - `/today` — lists due today
   - Reminder DMs include **Mark done** / **Show list**
4. Tap **Open app** when you need the full editor

## Database

Set `DATABASE_URL` to a Postgres DSN, e.g. `postgres://xoo:xoo@localhost:5433/xoo?sslmode=disable` (compose publishes Postgres on host port **5433**). The API creates tables on startup. Store tests use `TEST_DATABASE_URL` or `DATABASE_URL` and skip if unset.

## Docker

```bash
docker compose up --build
```

Compose starts Postgres, the API, the web app, and **nginx** as the public ingress:

| Host | Service |
|------|---------|
| `biblique.xooshe.app` | Next.js (`web`) |
| `biblique-api.xooshe.app` | Go API (`api`) |

Point those DNS names at the machine running Compose. Nginx listens on **80** (and **443** when you mount certs). API and web are not published on the host; only nginx and Postgres (`5433`) are.

Set in `.env` (see `.env.example`): `BOT_TOKEN`, `AUTH_SECRET`, `WEBAPP_URL=https://biblique.xooshe.app`, `CORS_ORIGIN=https://biblique.xooshe.app`, `NEXT_PUBLIC_API_URL=https://biblique-api.xooshe.app`, and optionally `NEXT_PUBLIC_TELEGRAM_API_URL` when the bot runs on a separate host. Rebuild `web` after changing `NEXT_PUBLIC_*` (they are compile-time).

TLS: put `nginx/certs/fullchain.pem` and `nginx/certs/privkey.pem` (SAN or wildcard covering both hosts). Without certs, nginx stays HTTP — put Cloudflare or another TLS terminator in front if Telegram needs HTTPS.

### Pre-built API + web images

To run only the apps from the registry (no build, no Postgres, no nginx):

```bash
docker compose -f docker-compose.apps.yml up -d
```

Images default to `hub.xdocker.ir/xooshe/biblique-api:latest` and `hub.xdocker.ir/xooshe/biblique-web:latest` (override with `API_IMAGE` / `WEB_IMAGE`). Pass runtime config in `.env`: `DATABASE_URL` (Postgres reachable from the containers, not `localhost`), `AUTH_SECRET`, `CORS_ORIGIN`, `COOKIE_SECURE`, plus `ENABLE_BOT=false` on the restricted host (omit `BOT_TOKEN` there). Web also receives `NEXT_PUBLIC_API_URL`, `NEXT_PUBLIC_TELEGRAM_API_URL`, `NEXT_PUBLIC_DEV_MODE`, `NEXT_PUBLIC_BOT_USERNAME`, and `API_PROXY_TARGET` (the `NEXT_PUBLIC_*` values are only used if the image reads them at start; they are normally baked at image build). API is published on **8080**, web on **3000** (`API_PORT` / `WEB_PORT` to change the host ports).

On the Telegram-facing host (same image, no web):

```bash
docker compose -f docker-compose.telegram.yml up -d
```

That instance needs `BOT_TOKEN`, `WEBAPP_URL`, `ENABLE_BOT=true`, and the **same** `DATABASE_URL` + `AUTH_SECRET` as the app API. It publishes on **8080** (`TELEGRAM_API_PORT` to change).

Local UI without Compose ingress still uses `npm run dev` and `go run` as above.

## API

Authenticated with `Authorization: Bearer <jwt>`, session cookie, or `Authorization: tma <initData>`.

| Method | Path |
|--------|------|
| POST | `/api/auth/telegram` |
| POST | `/api/auth/login` |
| POST | `/api/auth/logout` |
| PUT | `/api/me/credentials` |
| GET | `/api/me` |
| GET/POST | `/api/notes` |
| GET/PATCH/DELETE | `/api/notes/{id}` |
| GET/POST | `/api/checklists` |
| POST | `/api/checklists/bulk-delete` |
| GET/PATCH/DELETE | `/api/checklists/{id}` |
| POST | `/api/checklists/{id}/items` |
| PATCH/DELETE | `/api/checklists/{id}/items/{itemId}` |

Checklists support optional `due_date` (`YYYY-MM-DD`) and `due_time` (`HH:MM`) on the list and each item. Repeating lists use `repeat_rule`: `none` | `daily` | `weekly` | `weekdays` with optional `repeat_weekdays` (`0=Sun`…`6=Sat`). Future occurrences (~14 days) are materialized on list/create/update; structure edits sync forward in the series (done state does not).

Telegram reminders: set `notify_enabled`, `notify_offsets` (`at_due` | `15m` | `1h` | `1d`), and `notify_tz` on a checklist. The same offsets apply to the list and its items. A worker (requires `BOT_TOKEN` + `WEBAPP_URL`) polls every minute and DMs the user.
