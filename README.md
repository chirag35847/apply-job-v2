# LinkedIn Job Tracker

A personal, local tool that scrapes your LinkedIn "Jobs for you" recommended
feed, stores the postings in Postgres, and gives you a filterable React
dashboard with a favorite-companies list, auto-filling Easy Apply
applications from saved answers, and a resume editor that tailors a
keyword-matched PDF per job. Login happens by hand, through an embedded
remote-desktop view of a real Chrome window — your LinkedIn password never
touches this app's code.

## Stack

- **browser**: Chromium + Xvfb + noVNC, so you can see and drive a real,
  visible browser window from the frontend (for login) and the backend can
  later drive the same window headlessly via the Chrome DevTools Protocol.
  Chrome itself auto-restarts inside the container if it ever crashes.
- **backend**: Go (chi router, chromedp, pgx) — the scraping, Easy Apply
  automation, and resume-tailoring API server. Also bundles `tectonic` (a
  self-contained LaTeX engine) to compile resumes to PDF.
- **frontend**: React (Vite) — login panel, filters, job list, favorites,
  saved answers, and a resume editor, split-screen.
- **postgres**: jobs, favorite companies, saved Easy Apply answers, the
  saved resume .tex, and the saved session cookie.
- **ollama**: runs a small local LLM (`qwen2.5:3b-instruct` by default) used
  to suggest resume keyword tweaks — nothing leaves your machine, no API key.

Everything runs via `docker compose`; nothing needs installing on your host
beyond Docker. The Ollama model is pulled automatically on first run
(logged as "pulling ollama model..." — a couple of minutes, one-time), and
the LaTeX package bundle tectonic needs is pre-baked into the backend image
at build time, so resume compiles are fast (~1s) from the very first run.

## Running it

```bash
cd ~/linkedin-tracker
docker compose up -d --build
```

Then open **http://localhost:5173**.

First run takes a bit longer while images build. Postgres migrations run
automatically on backend startup, and a starting resume.tex is seeded if
none is saved yet.

## Logging in

1. In the frontend, click **Open login**.
2. A live view of the actual browser (via noVNC) appears below — log in to
   LinkedIn yourself there, including any 2FA or captcha.
3. Once you're on your feed, click **I've logged in**. The backend reads the
   `li_at` session cookie and stores it in Postgres so a restart doesn't log
   you out again.

## Using it

- **Fetch new jobs** scrapes your LinkedIn recommended-jobs feed (up to ~40
  postings per run) and upserts them into Postgres.
- Filter by keyword, company, location, or a years-of-experience range.
  YOE is read from LinkedIn's own fields when present; otherwise it's
  inferred from the job description text and shown with an "(inferred)"
  badge.
- Click the star on a company chip to add/remove it from your favorites;
  check "Favorite companies only" to filter down to them.
- Jobs LinkedIn supports **Easy Apply** on show a ⚡ badge — click it to
  tailor your resume for that job, then auto-fill the application:
  - **Tailoring**: the local model proposes keyword/phrasing edits against
    your saved resume for this job's description — it's instructed to only
    reword or add a synonym for something already on your resume, never
    invent new experience. You see every change (and anything it proposed
    but couldn't verify, and was therefore rejected) before anything is
    used.
  - **Auto-fill**: the backend opens Easy Apply and fills in anything it has
    a saved answer for (including attaching the tailored PDF, if you
    approved one, wherever the form asks for a resume). It stops and asks
    you, in the app, the first time it hits a question with no saved
    answer — your answer is saved for next time.
  - It **never clicks the final Submit** — once every question is answered
    it tells you to review and submit yourself in the browser panel.
- The **Saved Answers** panel (above the job filters) lists every answer
  you've given so far; add, edit, or remove them directly.
- The **resume editor** (right-hand pane) holds the single .tex source
  tailoring starts from — edit it, **Save**, and **Preview PDF** to compile
  and see it rendered inline.

## Notes & limitations

- **Scraping LinkedIn's logged-in pages is against their Terms of Service.**
  This tool only ever acts as your own logged-in browser session and never
  touches anyone else's data, but LinkedIn could still flag/rate-limit the
  account if run aggressively (its bot-detection has been observed firing
  during heavy testing). "Fetch new jobs" and Easy Apply are on-demand only
  by design — there's no background polling or scheduled automation.
- LinkedIn's DOM changes without notice and uses hashed, per-build CSS
  classes with no stable names — scraping and form-filling here deliberately
  key off accessibility attributes (`aria-label`, associated `<label>`s),
  `document.title`, and URL query params instead, which hold up far better.
  If something breaks, `backend/internal/scraper/jobs.go` (job data) and
  `backend/internal/scraper/apply.go` (Easy Apply field-filling) are the
  places to look.
- Chrome's own DevTools server only binds to loopback inside the `browser`
  container as a hardening measure; `browser/start.sh` runs a small `socat`
  relay on port 9223 so the backend container can still reach it. This is
  already handled — just worth knowing if you ever see connection errors
  after changing that container.
- The browser's Chrome profile (and your login) persists in the
  `chrome-profile` Docker volume across restarts. `docker compose down -v`
  wipes it (and the Postgres data, Ollama model, and compiled resume PDFs)
  if you ever want a clean slate.
- The local model is small (3B parameters, picked to fit comfortably
  alongside everything else in Docker Desktop's default memory allocation)
  — if you give Docker Desktop more RAM (Settings → Resources → Memory),
  bump `OLLAMA_MODEL` in `docker-compose.yml` to something larger (e.g.
  `qwen2.5:7b-instruct`) for better tailoring suggestions.

## Project layout

```
browser/    Chromium + Xvfb + noVNC image
backend/    Go API, scraper, resume tailoring
  internal/api/         HTTP handlers (jobs, apply, answers, resume, tailor)
  internal/scraper/     chromedp: login, job scraping, Easy Apply auto-fill
  internal/db/          Postgres queries + migrations
  internal/tailor/      Ollama client + conservative edit application
  internal/latex/       tectonic wrapper (compile .tex -> PDF)
  internal/resumeseed/  embedded starting resume.tex
frontend/   React (Vite) dashboard + resume editor, split-screen
docker-compose.yml
```
