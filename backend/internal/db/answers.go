package db

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"linkedin-tracker/backend/internal/models"
)

// ListSavedAnswers returns every saved answer, most recently updated first.
func ListSavedAnswers(ctx context.Context, pool *pgxpool.Pool) ([]models.SavedAnswer, error) {
	rows, err := pool.Query(ctx, `
		SELECT id, question_key, question_label, field_type, answer_value, created_at, updated_at
		FROM saved_answers ORDER BY updated_at DESC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []models.SavedAnswer{}
	for rows.Next() {
		var a models.SavedAnswer
		if err := rows.Scan(&a.ID, &a.QuestionKey, &a.QuestionLabel, &a.FieldType, &a.AnswerValue, &a.CreatedAt, &a.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// GetSavedAnswer looks up a saved answer by its normalized question key.
// Returns (nil, nil) — not an error — when there isn't one yet.
func GetSavedAnswer(ctx context.Context, pool *pgxpool.Pool, key string) (*models.SavedAnswer, error) {
	var a models.SavedAnswer
	err := pool.QueryRow(ctx, `
		SELECT id, question_key, question_label, field_type, answer_value, created_at, updated_at
		FROM saved_answers WHERE question_key = $1
	`, key).Scan(&a.ID, &a.QuestionKey, &a.QuestionLabel, &a.FieldType, &a.AnswerValue, &a.CreatedAt, &a.UpdatedAt)
	if err == pgx.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &a, nil
}

// UpsertSavedAnswer stores (or updates) the answer for a question key.
func UpsertSavedAnswer(ctx context.Context, pool *pgxpool.Pool, key, label, fieldType, value string) error {
	_, err := pool.Exec(ctx, `
		INSERT INTO saved_answers (question_key, question_label, field_type, answer_value)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (question_key) DO UPDATE SET
			question_label = EXCLUDED.question_label,
			field_type = EXCLUDED.field_type,
			answer_value = EXCLUDED.answer_value,
			updated_at = now()
	`, key, label, fieldType, value)
	return err
}

// DeleteSavedAnswer removes one saved answer by id.
func DeleteSavedAnswer(ctx context.Context, pool *pgxpool.Pool, id int64) error {
	_, err := pool.Exec(ctx, `DELETE FROM saved_answers WHERE id = $1`, id)
	return err
}
