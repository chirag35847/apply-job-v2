package db

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// GetResume returns the saved resume .tex content, or ("", zero time, false)
// if nothing has been saved yet.
func GetResume(ctx context.Context, pool *pgxpool.Pool) (content string, updatedAt time.Time, found bool, err error) {
	err = pool.QueryRow(ctx, `SELECT content, updated_at FROM resume WHERE id = 1`).Scan(&content, &updatedAt)
	if err == pgx.ErrNoRows {
		return "", time.Time{}, false, nil
	}
	if err != nil {
		return "", time.Time{}, false, err
	}
	return content, updatedAt, true, nil
}

// SaveResume stores (or replaces) the single saved resume.
func SaveResume(ctx context.Context, pool *pgxpool.Pool, content string) error {
	_, err := pool.Exec(ctx, `
		INSERT INTO resume (id, content) VALUES (1, $1)
		ON CONFLICT (id) DO UPDATE SET content = EXCLUDED.content, updated_at = now()
	`, content)
	return err
}
