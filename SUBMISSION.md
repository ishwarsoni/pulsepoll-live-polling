# Submission checklist — HCL GUVI developer internship task

Send to: **devhiring@hclguvi.com**
(No deadline was stated in the task email or PDF — submit as soon as the
three items below are ready.)

## The three required items

- [x] **GitHub repo (public):** https://github.com/ishwarsoni/pulsepoll-live-polling
  - Push this folder as its own repo. Confirm no `.env` files are included
    (`.gitignore` already excludes them) and the repo is set to Public.
- [x] **Live deployed link:** https://pulsepoll-live-polling.vercel.app (backend https://pulsepoll-api-p9ej.onrender.com, health /health verified live 21 Dec 2026)
  - Frontend on Vercel (root directory `frontend`, `VITE_API_URL` set to the
    backend URL), backend on Render (`render.yaml` blueprint), MongoDB Atlas
    M0, Upstash Redis. Steps in `README.md` → Deployment.
  - Before submitting, open the live link in a private/incognito window and
    run the full flow: sign up → create poll → open share link in a second
    browser → vote → watch the first screen update without refreshing.
  - Note: Render free tier sleeps when idle; first load can take ~1 minute.
    Open the link once shortly before sending the email so it is awake.
- [ ] **Video (3–5 min, unlisted YouTube or public Google Drive):** `________`
  - Must cover, as the task asks:
    1. Demo the flow: create poll → share link → vote from another
       browser/phone → results move live on both screens.
    2. The one challenge that gave you the most trouble, and how you
       solved it. (Honest candidates from this build: keeping Redis counts
       exact when votes race / rebuilding counts from MongoDB after a Redis
       flush; making SSE survive proxies with heartbeats; enforcing
       one-vote-per-person in the database instead of trusting the client.)
    3. AI tools: which ones you used, how they helped, and where they got
       in the way. Be specific and honest — the task explicitly allows AI
       help and asks this directly.
  - The video is **mandatory, not optional** — the PDF says the application
    may be rejected if any point is not followed.
  - Also be ready for technical interviews: explain why Redis + SSE, how
    duplicate votes are prevented, and where validation happens.

## Draft submission email (do not send until links are filled in)

Subject: Developer Internship Task Submission — Ishwar Soni

> Dear HCL GUVI Hiring Team,
>
> Thank you for sharing the developer internship task. I have built
> **PulsePoll**, a live polling tool: a user signs up, creates a poll,
> shares the link, and the audience votes while results update in real
> time on everyone's screen without refreshing.
>
> - **GitHub repo:** https://github.com/ishwarsoni/pulsepoll-live-polling
> - **Live link:** https://pulsepoll-live-polling.vercel.app
> - **Video (3–5 min):** <paste unlisted YouTube / Drive link>
>
> The stack is exactly as required: React frontend, Go (Gin) backend,
> MongoDB as the source of truth, and Redis driving the live vote counts
> and pub/sub updates (streamed to browsers over Server-Sent Events).
> Poll creation and management sit behind login/signup, and all input is
> validated on the backend. The README in the repo explains the
> architecture, key decisions, and how to run it locally.
>
> One note: the backend is on a free-tier host that sleeps when idle, so
> the first load may take up to a minute to wake up; after that it is
> responsive.
>
> I would be glad to walk through the project and my decisions in an
> interview.
>
> Best regards,
> Ishwar Soni
> GitHub: https://github.com/ishwarsoni
> LinkedIn: https://www.linkedin.com/in/ishwar-soni-cs/
