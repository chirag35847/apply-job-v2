CREATE TABLE IF NOT EXISTS saved_answers (
    id             SERIAL PRIMARY KEY,
    question_key   TEXT NOT NULL UNIQUE,
    question_label TEXT NOT NULL,
    field_type     TEXT NOT NULL,
    answer_value   TEXT NOT NULL,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);
