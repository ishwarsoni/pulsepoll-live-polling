# Requirements checklist — HCL GUVI developer internship task

Every point from `GUVI-developer-internship-v3.pdf`, mapped to how this
project satisfies it and where the evidence is. Audited before submission.

## Problem statement

| # | Requirement | How it's satisfied | Evidence |
|---|-------------|--------------------|----------|
| 1 | Live polling tool: create poll → share link → audience votes → live results | Full flow implemented end to end | `frontend/src/pages/Dashboard.tsx` (create + copy link), `frontend/src/pages/PollPage.tsx` (`/p/:slug` vote + results) |
| 2 | Results update live, no refresh needed ("truly real-time") | Vote → Redis `HINCRBY` + `PUBLISH` → backend forwards via Server-Sent Events → React re-renders animated bars | `backend/internal/store/store.go` (`CastVote`, `publish`), `backend/internal/handlers/handlers.go` (`stream`), `PollPage.tsx` (`EventSource`) |
| 3 | Build something you'd be proud to show | Custom design system, animated bars, live indicator, responsive | `frontend/src/styles.css`, `frontend/src/components/Results.tsx` |

## Required tech stack — all four doing real work

| Layer | Requirement | Real work it does |
|-------|-------------|-------------------|
| Frontend | React | React 19 + Vite + TypeScript SPA (`frontend/`) |
| Backend | Go (Gin) | All API routes, auth middleware, validation, SSE (`backend/`, Gin router in `internal/handlers`) |
| Database | MongoDB | Users, polls, votes collections via official driver; unique indexes enforce email/slug/one-vote rules (`internal/store/store.go` `ensureIndexes`) |
| Realtime | Redis driving live updates/counts, not decorative | Vote counts in a Redis hash per poll (`poll:<slug>:counts`), pub/sub channel per poll (`poll:<slug>:events`) drives every live update; counts rebuilt from MongoDB if Redis is wiped (`ensureCounts`) |

## Points to remember

| Requirement | How it's satisfied | Evidence |
|-------------|--------------------|----------|
| Separation of concerns: frontend/backend in own folders, no mixed concerns in one file | `frontend/` and `backend/` fully separate; backend split into `config`, `models`, `validate`, `auth`, `store`, `handlers`; frontend split into `pages`, `components`, `api.ts` | Project tree in `README.md` |
| Validate on the backend, never trust client input | Every input checked server-side before DB: email format, password 8–72, name length, question 5–200, description ≤500, 2–6 options, option ≤80, duplicate options rejected, voter id format, vote option must belong to poll, poll must be open | `backend/internal/validate/validate.go` + tests in `validate_test.go`; checks in `handlers.go` and `store.CastVote` |
| Truly real-time (refresh = fail) | Redis pub/sub + SSE push; heartbeat keeps stream alive; `EventSource` auto-reconnects; live/reconnecting badge in UI | `handlers.stream`, `PollPage.tsx` |
| Basic authentication before creating/managing polls | Signup/login with bcrypt-hashed passwords + JWT (HS256, 7 days); `requireAuth` middleware protects create/list/close/reopen/delete; ownership checked on manage actions | `backend/internal/auth/auth.go`, `handlers.requireAuth`; unauthenticated create returns 401 (integration-tested) |
| Actually deployed to a live link | Everything prepared: `backend/Dockerfile`, `render.yaml`, `frontend/vercel.json` SPA rewrites, env examples, CORS from env, `/health` endpoint. **Deployment itself is done by the owner** (needs their Vercel/Render/Atlas/Upstash accounts) | See "Deployment" in `README.md`; status in `SUBMISSION.md` |

## Project structure

| Requirement | Status |
|-------------|--------|
| Sensible structure, frontend/backend boundary obvious | ✅ `frontend/`, `backend/`, root `README.md` |
| README: how to run + key decisions | ✅ `README.md` (local run, env vars, API table, architecture, decisions, deployment) |

## Evaluation criteria

| Criterion | How it's addressed |
|-----------|--------------------|
| Actually works end to end under real use, not happy-path only | Duplicate vote rejected (409, unique index), closed poll rejects votes (409) and shows final results, invalid option rejected (400), unknown poll 404, deleted poll notifies watchers live, SSE reconnects automatically, loading/empty/error states in UI, counts survive Redis loss (rebuild from MongoDB) |
| Real use of the stack | See stack table above; Redis counts + pub/sub are on the hot path of every vote and result read |
| Code quality & security | Small single-purpose packages, comments explaining *why*, backend validation, bcrypt, JWT algorithm pinned to HS256, no password hashes in API responses, generic login errors, 64 KB body cap, CORS allow-list, security headers, secrets via env only, `.gitignore` excludes `.env` |
| UI/UX, judgment, polish | Landing + auth, dashboard with create/manage, public poll page, animated result bars with % and counts, copy-link feedback, live badge, mobile responsive, one forced theme so colours match on every device/mode |
| Extra features that make sense | Close/reopen poll, delete poll, share-link copy, already-voted state, your-vote highlight, leader highlight. Nothing added just for show |
| Live link works and holds up | Deployment prepared for Vercel + Render + Atlas + Upstash free tiers; `/health` reports Mongo/Redis status; graceful shutdown; DB timeouts on every request |
| Video: clear, honest, answers the questions | `SUBMISSION.md` has the recording checklist: biggest challenge + how solved, AI tools used and how they helped/got in the way. **Mandatory, 3–5 min** |

## Submission

| Item | Status |
|------|--------|
| Public GitHub repo link | ⏳ Owner to push and paste link in `SUBMISSION.md` |
| Live deployed link | ⏳ Owner to deploy (steps in `README.md`) and paste link |
| 3–5 min video (unlisted YouTube / public Drive) | ⏳ Owner to record — checklist in `SUBMISSION.md` |
| Email everything to devhiring@hclguvi.com | ⏳ Draft ready in `SUBMISSION.md`, not sent |

## Verification performed locally

- `go vet ./...`, `go build ./...`, `go test ./...` — see audit notes below.
- `npm run build` (TypeScript check + Vite production build).
- End-to-end smoke test against real MongoDB + Redis binaries:
  signup → login → create poll → public fetch → SSE subscribe → vote →
  live event received → duplicate vote rejected → closed poll rejects vote →
  counts rebuilt after Redis flush. Results recorded below after the run.

### Audit notes (local run, 21 Dec 2026)

- Backend: `go vet ./...` clean, `go build` succeeds, `go test ./...`
  passes (`auth` and `validate` packages). `gofmt` clean.
- Frontend: `npm run build` passes (TypeScript strict check + Vite
  production build, ~240 KB JS / 75 KB gzip).
- Integration smoke test against real MongoDB 8.0.4 + Redis 8.12.2
  binaries: **34/34 checks passed**, covering health, auth required for
  poll creation (401), signup/login, duplicate email (409), invalid input
  (400), duplicate options (400), poll creation, public fetch, unknown
  poll (404), SSE initial event, vote, **SSE live event received after the
  vote with updated totals**, duplicate vote (409), invalid option (400),
  invalid voter id (400), exact counts after bulk votes, my-polls listing,
  non-owner management blocked (404), Redis hash holding the counts,
  **counts rebuilt exactly after `FLUSHALL`**, voting after rebuild,
  close → vote rejected (409) → reopen, CORS allow/block, delete → 404 and
  Redis keys removed.
- Not verified locally: actual cloud deployment (needs the owner's
  Vercel/Render/Atlas/Upstash accounts — everything is prepared, see
  `SUBMISSION.md`); Docker image build (no Docker in the build
  environment — the Dockerfile uses the standard multi-stage pattern and
  the same `go build` is verified natively); visual check in a real
  browser (build passes; layout is responsive CSS).
