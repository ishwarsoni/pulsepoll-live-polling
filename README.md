# PulsePoll — Live Polling Tool

Create a poll, share one link, and watch results update **live** as votes
come in — no refresh, for anyone watching.

**Flow:** Create poll → Share link → Audience votes → Live results

Built for the HCL GUVI developer internship task.

**Live:** https://pulsepoll-live-polling.vercel.app · **API:** https://pulsepoll-api-p9ej.onrender.com/health

## Tech stack

| Layer    | Technology                          | What it does here |
|----------|-------------------------------------|-------------------|
| Frontend | React + Vite + TypeScript           | Landing/auth, dashboard, public poll page with animated live results |
| Backend  | Go + Gin                            | REST API, auth, validation, SSE streaming |
| Database | MongoDB (official Go driver)        | Source of truth: users, polls, every vote |
| Realtime | Redis (go-redis)                    | Live vote counts (hash per poll) + pub/sub that pushes updates |

## How the real-time part works

```
 Browser A (voter)          Go backend              MongoDB
      │  POST /vote ──────────▶│  insert vote ────────▶│ (unique index:
      │                        │                       │  one vote/voter)
      │                        │  HINCRBY counts ──┐   │
      │                        │  PUBLISH results ─┤   ▼
      │                        │                   Redis
 Browser B (watching)          │  ◀── pub/sub ─────┘
      │  GET /stream (SSE) ◀──│  forwards each published
      └─ bars animate live     │  result immediately
```

1. When a vote arrives, the backend validates it, inserts it into MongoDB
   (a unique index on `(pollId, voterId)` makes double voting impossible),
   increments the option's count in a Redis hash (`HINCRBY`), and publishes
   the updated results to a Redis channel for that poll.
2. Every browser viewing the poll holds one Server-Sent Events (SSE)
   connection (`GET /api/polls/:slug/stream`). The backend subscribes to the
   poll's Redis channel and forwards each message down the SSE connection.
3. The React page updates state from each event, and CSS transitions animate
   the result bars. No polling, no refresh.

**Why SSE and not WebSockets?** Updates only flow server → client, so SSE is
the simpler tool: plain HTTP, automatic reconnection built into the browser's
`EventSource`, and no extra protocol to debug.

**Why Redis for counts?** Reading results is one `HGETALL` instead of
counting vote documents, increments are atomic under concurrency, and
pub/sub fans updates out to every watcher (and would keep working if the
backend scaled to multiple instances). If Redis is ever wiped, counts are
rebuilt from the votes collection in MongoDB — Redis is a fast cache and
message bus, MongoDB stays the source of truth.

## Project structure

```
guvi-live-poll/
├── frontend/                 React + Vite + TypeScript
│   ├── src/
│   │   ├── pages/            Landing (auth), Dashboard, PollPage (public)
│   │   ├── components/       Results bars, CopyLink
│   │   ├── api.ts            API client, session + voter id storage
│   │   ├── App.tsx           Routing (/ and /p/:slug)
│   │   └── styles.css        Design system (one forced light theme)
│   ├── vercel.json           SPA rewrites so /p/:slug works when deployed
│   └── .env.example
├── backend/                  Go + Gin
│   ├── main.go               Startup, graceful shutdown
│   ├── internal/
│   │   ├── config/           Environment configuration
│   │   ├── models/           MongoDB documents + API shapes
│   │   ├── validate/         All server-side input validation (+ tests)
│   │   ├── auth/             bcrypt hashing, JWT, slug generation (+ tests)
│   │   ├── store/            The only MongoDB/Redis code
│   │   └── handlers/         HTTP routes, middleware, SSE endpoint
│   ├── Dockerfile            Multi-stage build, small final image
│   └── .env.example
├── docker-compose.yml        Local MongoDB + Redis + backend
├── render.yaml               Render blueprint for the backend
├── REQUIREMENTS.md           Task requirements mapped to evidence
└── SUBMISSION.md             Submission checklist + draft email
```

Frontend and backend are fully separate folders with separate toolchains;
they only talk over HTTP/JSON (plus the SSE stream).

## Run it locally

### Option A — Docker Compose (backend + databases)

```bash
docker compose up --build        # MongoDB, Redis, backend on :8080
cd frontend && npm install && npm run dev   # frontend on :5173
```

Open http://localhost:5173

### Option B — Everything manually

You need Go 1.26+, Node 20+, MongoDB and Redis running locally.

```bash
# Terminal 1 — backend
cd backend
cp .env.example .env             # defaults work for local Mongo/Redis
go run .

# Terminal 2 — frontend
cd frontend
npm install
npm run dev
```

The Vite dev server proxies `/api` to the backend on `:8080`, so no CORS
setup is needed locally.

### Tests

```bash
cd backend && go vet ./... && go test ./...   # validation, JWT, slug tests
cd frontend && npm run build                  # type-check + production build
```

## Environment variables

Backend (see `backend/.env.example`):

| Variable          | Purpose                                            | Local default |
|-------------------|----------------------------------------------------|---------------|
| `PORT`            | API port (hosts inject this)                       | `8080` |
| `MONGODB_URI`     | MongoDB connection string                          | `mongodb://localhost:27017` |
| `MONGODB_DB`      | Database name                                      | `pulsepoll` |
| `REDIS_URL`       | Redis URL (`rediss://…` for Upstash TLS)           | `redis://localhost:6379` |
| `JWT_SECRET`      | Signs login tokens — long random string, mandatory in production | dev-only fallback |
| `FRONTEND_ORIGIN` | Allowed CORS origin(s), comma-separated            | `http://localhost:5173` |
| `APP_ENV`         | `production` enables release mode + strict secret  | `development` |

Frontend (see `frontend/.env.example`): `VITE_API_URL` — backend origin for
production builds; leave unset locally.

## API

| Method | Endpoint                    | Auth | Description |
|--------|-----------------------------|------|-------------|
| GET    | `/health`                   | –    | Reports MongoDB + Redis status |
| POST   | `/api/auth/signup`          | –    | Create account, returns JWT |
| POST   | `/api/auth/login`           | –    | Log in, returns JWT |
| GET    | `/api/auth/me`              | ✓    | Current user from token |
| POST   | `/api/polls`                | ✓    | Create poll (2–6 options) |
| GET    | `/api/polls/mine`           | ✓    | Your polls with live counts |
| GET    | `/api/polls/:slug`          | –    | Public poll + results |
| POST   | `/api/polls/:slug/vote`     | –    | Vote once per browser |
| GET    | `/api/polls/:slug/stream`   | –    | SSE stream of live results |
| POST   | `/api/polls/:slug/close`    | ✓ owner | Close voting |
| POST   | `/api/polls/:slug/reopen`   | ✓ owner | Reopen voting |
| DELETE | `/api/polls/:slug`          | ✓ owner | Delete poll + votes |

Errors are JSON: `{ "error": "human-readable message" }` with a sensible
HTTP status (400 validation, 401 auth, 404 not found, 409 conflict such as
duplicate vote / closed poll / email taken).

## Key decisions

- **Auth:** email + password, bcrypt-hashed, JWT (HS256, 7-day expiry)
  bearer tokens. Only creating/managing polls needs an account; voting is
  open to anyone with the link, as an audience should be.
- **One vote per person:** each browser generates a stable anonymous voter
  id (localStorage). A MongoDB unique index on `(pollId, voterId)` enforces
  it in the database, so even racing requests cannot double-vote. Changing
  a vote is intentionally not supported.
- **Validation on the backend, always:** email format, password length
  (8–72, bcrypt's limit), question/option lengths, 2–6 options, duplicate
  options rejected, vote's option must belong to the poll, poll must be
  open. The frontend validates too, but only for UX.
- **Share links:** `/p/<8-char random slug>` using `crypto/rand`, unique
  index in MongoDB, retry on collision.
- **Ownership checks:** close/reopen/delete filter by `ownerId`, so one
  user cannot manage another's poll even by guessing a slug.
- **Security basics:** password hashes never leave the server, login errors
  don't reveal whether an email exists, request bodies capped at 64 KB,
  CORS restricted to configured origins, security headers set, secrets only
  via environment variables.
- **Extras kept sensible:** close/reopen polls, delete, copy-link with
  feedback, live/reconnecting indicator, already-voted and closed states,
  empty/loading/error states, mobile-responsive layout.

## Deployment (free tier)

- **Frontend:** Vercel — import the repo, root directory `frontend`,
  set `VITE_API_URL` to the backend URL. `vercel.json` handles SPA routing.
- **Backend:** Render free web service using `backend/Dockerfile`
  (`render.yaml` blueprint included). Set `MONGODB_URI`, `REDIS_URL`,
  `FRONTEND_ORIGIN` (the Vercel URL) in the dashboard; `JWT_SECRET` is
  generated by the blueprint.
- **MongoDB:** Atlas free M0 cluster; allow network access from anywhere
  (Render free has no static IP) and use a strong database password.
- **Redis:** Upstash free database; use its `rediss://` URL.

Note: Render's free tier sleeps after inactivity, so the first request
after a quiet period can take ~30–60s to wake. The `/health` endpoint is
configured as Render's health check.

## AI use (honest note for the submission video)

AI tools were used while building this project — the submission video
explains which ones, how they helped, and where they got in the way, as the
task requires. The architecture decisions above are the ones to be able to
explain in the technical interview rounds.
