package db

import (
	"context"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// StoredCookie mirrors the subset of a browser cookie we need to persist
// and later replay into Chrome via the DevTools protocol.
type StoredCookie struct {
	Name     string  `json:"name"`
	Value    string  `json:"value"`
	Domain   string  `json:"domain"`
	Path     string  `json:"path"`
	Expires  float64 `json:"expires"`
	HTTPOnly bool    `json:"httpOnly"`
	Secure   bool    `json:"secure"`
}

// SaveSession persists the current cookie jar as the (single) active session,
// deactivating any previous one.
func SaveSession(ctx context.Context, pool *pgxpool.Pool, cookies []StoredCookie) error {
	raw, err := json.Marshal(cookies)
	if err != nil {
		return err
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, `UPDATE sessions SET is_active = FALSE`); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO sessions (cookies, is_active) VALUES ($1, TRUE)`, raw); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// LoadActiveSession returns the most recently saved active session's cookies, if any.
func LoadActiveSession(ctx context.Context, pool *pgxpool.Pool) ([]StoredCookie, *time.Time, error) {
	var raw []byte
	var loggedInAt time.Time
	err := pool.QueryRow(ctx, `
		SELECT cookies, logged_in_at FROM sessions
		WHERE is_active = TRUE
		ORDER BY logged_in_at DESC LIMIT 1
	`).Scan(&raw, &loggedInAt)
	if err == pgx.ErrNoRows {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	var cookies []StoredCookie
	if err := json.Unmarshal(raw, &cookies); err != nil {
		return nil, nil, err
	}
	return cookies, &loggedInAt, nil
}

// ClearActiveSession deactivates whatever session is currently marked active
// (used when we detect LinkedIn has logged the session out).
func ClearActiveSession(ctx context.Context, pool *pgxpool.Pool) error {
	_, err := pool.Exec(ctx, `UPDATE sessions SET is_active = FALSE`)
	return err
}
