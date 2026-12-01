CREATE TABLE IF NOT EXISTS sessions (
    id          SERIAL PRIMARY KEY,
    cookies     JSONB NOT NULL,
    is_active   BOOLEAN NOT NULL DEFAULT TRUE,
    logged_in_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS favorite_companies (
    id          SERIAL PRIMARY KEY,
    company     TEXT NOT NULL UNIQUE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS jobs (
    id              SERIAL PRIMARY KEY,
    linkedin_job_id TEXT NOT NULL UNIQUE,
    title           TEXT NOT NULL,
    company         TEXT NOT NULL,
    location        TEXT,
    job_url         TEXT NOT NULL,
    description     TEXT,
    employment_type TEXT,
    seniority       TEXT,
    salary_text     TEXT,
    yoe_min         INTEGER,
    yoe_max         INTEGER,
    yoe_explicit    BOOLEAN NOT NULL DEFAULT FALSE,
    posted_text     TEXT,
    scraped_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    raw_json        JSONB
);

CREATE INDEX IF NOT EXISTS idx_jobs_company ON jobs (company);
CREATE INDEX IF NOT EXISTS idx_jobs_yoe_min ON jobs (yoe_min);
CREATE INDEX IF NOT EXISTS idx_jobs_location ON jobs (location);
