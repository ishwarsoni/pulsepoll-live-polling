# PulsePoll submission video — 3 to 5 minute script

Record screen + voice. Keep two windows ready: Window A logged in on the
dashboard, Window B (incognito or phone) for voting. Open the live link
once a minute before recording so the free backend is awake.

Live link: https://pulsepoll-live-polling.vercel.app
Repo: https://github.com/ishwarsoni/pulsepoll-live-polling

## 0:00–0:30 — Intro
"Hi, I am Ishwar Soni. For the HCL GUVI developer internship task I built
PulsePoll, a live polling tool. A user signs up, creates a poll, shares one
link, and the audience votes while results update live on everyone's screen,
with no refresh. The stack is React on the frontend, Go with Gin on the
backend, MongoDB, and Redis."

## 0:30–2:00 — Live demo
1. Sign up / log in (poll creation is behind authentication).
2. Create a poll with 3 options, copy the share link.
3. Open the link in the second window, vote there.
4. Show Window A: the bars and percentages move on their own — point out
   the Live badge. Vote again from a phone if possible.
5. Show that voting twice from the same browser is blocked, then close the
   poll and show the final results state.

## 2:00–3:15 — Architecture (show repo folders briefly)
"MongoDB is the source of truth — users, polls, and every vote. Redis does
the real-time work: vote counts live in a Redis hash, and each vote
publishes an event on a Redis pub/sub channel. The Go backend streams those
events to browsers over Server-Sent Events, so every open screen updates
instantly. All input is validated on the backend, passwords are hashed with
bcrypt, and sessions use JWT. Frontend and backend are separate folders."

## 3:15–4:15 — The biggest challenge
"The hardest part was keeping the live counts exactly correct. If Redis is
cleared or restarts, counts must rebuild from MongoDB without double
counting votes that arrive during the rebuild, and two people voting at the
same moment must not corrupt the totals. I solved it by making MongoDB the
source of truth with a unique index per voter per poll, seeding Redis counts
from MongoDB only when they are missing, and ordering the vote write so the
database record lands before the Redis increment and publish. I verified it
by flushing Redis completely and checking the counts rebuilt exactly."

## 4:15–5:00 — AI tools, honestly
"Yes, I used an AI assistant while building this. It helped me scaffold the
project structure, write the Go and React code faster, and set up the free
deployment. Where it got in the way: generated code still needed checking —
for example deployment region and environment configuration needed manual
verification, and I had to test the full flow end to end myself. I made sure
I understand the architecture — why Redis plus SSE, how duplicate votes are
prevented, and where validation happens — because I know I will be asked
about it in interviews. Thank you, and I would be glad to walk through the
code in detail."

## Before uploading
- Length 3–5 minutes, voice clear, live demo actually visible.
- Upload unlisted on YouTube or public Google Drive link.
- Paste the link into SUBMISSION.md and the submission email.
