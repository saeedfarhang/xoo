# Xoo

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
- A Telegram bot token from [@BotFather](https://t.me/BotFather)
- HTTPS URL for the mini app (Telegram requires HTTPS for WebApp buttons) — use a tunnel in local dev

If Go module downloads return 403, route traffic through your local proxy:

```bash
export HTTP_PROXY=http://localhost:20171
export HTTPS_PROXY=http://localhost:20171
export GOPROXY=https://proxy.golang.org,direct
```

For packages that still 403 on `proxy.golang.org` (e.g. some `modernc.org/*`), use `GOPROXY=direct` with the same HTTP proxy.
## Setup

```bash
cp .env.example .env
# edit BOT_TOKEN, WEBAPP_URL, etc.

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

Set `DEV_MODE=true` for the API and `NEXT_PUBLIC_DEV_MODE=true` for the web app. The UI sends `X-Dev-User-Id: 1` and skips Telegram `initData`.

### Bot

1. Create a bot with BotFather
2. Set `BOT_TOKEN` and `WEBAPP_URL` (https) in `.env`
3. `/start` the bot — use the menu or commands without opening the app:
   - `/notes` — browse & open notes
   - `/lists` — browse checklists; tap items to toggle
   - `/today` — lists due today
   - Reminder DMs include **Mark done** / **Show list**
4. Tap **Open app** when you need the full editor

## Docker

```bash
docker compose up --build
```

## API

Authenticated with `Authorization: tma <initData>` or `X-Telegram-Init-Data`.

| Method | Path |
|--------|------|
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
