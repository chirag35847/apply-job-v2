CREATE TABLE IF NOT EXISTS resume (
    id         INTEGER PRIMARY KEY DEFAULT 1 CHECK (id = 1),
    content    TEXT NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
