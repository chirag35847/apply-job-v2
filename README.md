# LinkedIn Job Tracker

A personal, local tool that scrapes your LinkedIn "Jobs for you" recommended
feed, stores the postings in Postgres, and gives you a filterable React
dashboard with a favorite-companies list. Login happens by hand, through an
embedded remote-desktop view of a real Chrome window — your LinkedIn password
never touches this app's code.

## Stack

- **browser**: Chromium + Xvfb + noVNC, so you can see and drive a real,
  visible browser window from the frontend (for login) and the backend can
  later drive the same window headlessly via the Chrome DevTools Protocol.
- **backend**: Go (chi router, chromedp, pgx) — the scraping + API server.
- **frontend**: React (Vite) — login panel, filters, job list, favorites.
- **postgres**: stores jobs, favorite companies, and the saved session cookie.

Everything runs via `docker compose`; nothing needs installing on your host
beyond Docker.

## Running it

```bash
cd ~/linkedin-tracker
docker compose up -d --build
```

Then open **http://localhost:5173**.

First run takes a bit longer while images build. Postgres migrations run
automatically on backend startup.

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

## Notes & limitations

- **Scraping LinkedIn's logged-in pages is against their Terms of Service.**
  This tool only ever acts as your own logged-in browser session and never
  touches anyone else's data, but LinkedIn could still flag/rate-limit the
  account if run aggressively. "Fetch new jobs" is on-demand only by design
  — there's no background polling.
- LinkedIn's DOM changes without notice. If scraping starts returning empty
  results, the CSS selectors in `backend/internal/scraper/selectors.go` are
  the first place to check and fix — they're isolated there for exactly
  this reason.
- Chrome's own DevTools server only binds to loopback inside the `browser`
  container as a hardening measure; `browser/start.sh` runs a small `socat`
  relay on port 9223 so the backend container can still reach it. This is
  already handled — just worth knowing if you ever see connection errors
  after changing that container.
- The browser's Chrome profile (and your login) persists in the
  `chrome-profile` Docker volume across restarts. `docker compose down -v`
  wipes it (and the Postgres data) if you ever want a clean slate.

## Project layout

```
browser/    Chromium + Xvfb + noVNC image
backend/    Go API + scraper
  internal/api/       HTTP handlers
  internal/scraper/   chromedp login/scrape logic, YOE extraction, selectors
  internal/db/        Postgres queries + migrations
frontend/   React (Vite) dashboard
docker-compose.yml
```
