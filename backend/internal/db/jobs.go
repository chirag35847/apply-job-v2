package db

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"linkedin-tracker/backend/internal/models"
)

// GetJobByLinkedInID looks up a single job by its LinkedIn job id. Returns
// (nil, nil) — not an error — if it isn't in the DB (e.g. it hasn't been
// fetched yet).
func GetJobByLinkedInID(ctx context.Context, pool *pgxpool.Pool, linkedinJobID string) (*models.Job, error) {
	var j models.Job
	err := pool.QueryRow(ctx, `
		SELECT id, linkedin_job_id, title, company, location, job_url, description,
			employment_type, seniority, salary_text, yoe_min, yoe_max, yoe_explicit,
			easy_apply, posted_text, scraped_at
		FROM jobs WHERE linkedin_job_id = $1
	`, linkedinJobID).Scan(&j.ID, &j.LinkedInJobID, &j.Title, &j.Company, &j.Location, &j.JobURL, &j.Description,
		&j.EmploymentType, &j.Seniority, &j.SalaryText, &j.YOEMin, &j.YOEMax, &j.YOEExplicit,
		&j.EasyApply, &j.PostedText, &j.ScrapedAt)
	if err == pgx.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &j, nil
}

// UpsertJob inserts a job or refreshes it (by LinkedIn job id) if it already exists.
func UpsertJob(ctx context.Context, pool *pgxpool.Pool, j models.Job) error {
	raw, _ := json.Marshal(j)
	_, err := pool.Exec(ctx, `
		INSERT INTO jobs (linkedin_job_id, title, company, location, job_url, description,
			employment_type, seniority, salary_text, yoe_min, yoe_max, yoe_explicit, easy_apply, posted_text, raw_json)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)
		ON CONFLICT (linkedin_job_id) DO UPDATE SET
			title = EXCLUDED.title,
			company = EXCLUDED.company,
			location = EXCLUDED.location,
			job_url = EXCLUDED.job_url,
			description = EXCLUDED.description,
			employment_type = EXCLUDED.employment_type,
			seniority = EXCLUDED.seniority,
			salary_text = EXCLUDED.salary_text,
			yoe_min = EXCLUDED.yoe_min,
			yoe_max = EXCLUDED.yoe_max,
			yoe_explicit = EXCLUDED.yoe_explicit,
			easy_apply = EXCLUDED.easy_apply,
			posted_text = EXCLUDED.posted_text,
			scraped_at = now(),
			raw_json = EXCLUDED.raw_json
	`, j.LinkedInJobID, j.Title, j.Company, j.Location, j.JobURL, j.Description,
		j.EmploymentType, j.Seniority, j.SalaryText, j.YOEMin, j.YOEMax, j.YOEExplicit, j.EasyApply, j.PostedText, raw)
	return err
}

// ListJobs returns jobs matching the given filter, newest-scraped first,
// annotated with whether their company is on the favorites list.
func ListJobs(ctx context.Context, pool *pgxpool.Pool, f models.JobFilter) ([]models.Job, error) {
	clauses := []string{"1=1"}
	args := []any{}
	argN := func() string {
		args = append(args, nil)
		return fmt.Sprintf("$%d", len(args))
	}
	set := func(v any) string {
		p := argN()
		args[len(args)-1] = v
		return p
	}

	if f.Company != "" {
		clauses = append(clauses, "company ILIKE "+set("%"+f.Company+"%"))
	}
	if f.Keyword != "" {
		kw := "%" + f.Keyword + "%"
		p1 := set(kw)
		args = append(args, kw)
		p2 := fmt.Sprintf("$%d", len(args))
		clauses = append(clauses, fmt.Sprintf("(title ILIKE %s OR description ILIKE %s)", p1, p2))
	}
	if f.Location != "" {
		clauses = append(clauses, "location ILIKE "+set("%"+f.Location+"%"))
	}
	if f.MinYOE != nil {
		clauses = append(clauses, "(yoe_max IS NULL OR yoe_max >= "+set(*f.MinYOE)+")")
	}
	if f.MaxYOE != nil {
		clauses = append(clauses, "(yoe_min IS NULL OR yoe_min <= "+set(*f.MaxYOE)+")")
	}
	if f.FavoritesOnly {
		clauses = append(clauses, "company IN (SELECT company FROM favorite_companies)")
	}

	query := `
		SELECT j.id, j.linkedin_job_id, j.title, j.company, j.location, j.job_url, j.description,
			j.employment_type, j.seniority, j.salary_text, j.yoe_min, j.yoe_max, j.yoe_explicit,
			j.easy_apply, j.posted_text, j.scraped_at,
			EXISTS(SELECT 1 FROM favorite_companies fc WHERE fc.company = j.company) AS is_favorite
		FROM jobs j
		WHERE ` + strings.Join(clauses, " AND ") + `
		ORDER BY j.scraped_at DESC
	`

	rows, err := pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	jobs := []models.Job{}
	for rows.Next() {
		var j models.Job
		if err := rows.Scan(&j.ID, &j.LinkedInJobID, &j.Title, &j.Company, &j.Location, &j.JobURL, &j.Description,
			&j.EmploymentType, &j.Seniority, &j.SalaryText, &j.YOEMin, &j.YOEMax, &j.YOEExplicit,
			&j.EasyApply, &j.PostedText, &j.ScrapedAt, &j.IsFavorite); err != nil {
			return nil, err
		}
		jobs = append(jobs, j)
	}
	return jobs, rows.Err()
}

// ListFavoriteCompanies returns every starred company.
func ListFavoriteCompanies(ctx context.Context, pool *pgxpool.Pool) ([]models.FavoriteCompany, error) {
	rows, err := pool.Query(ctx, `SELECT id, company, created_at FROM favorite_companies ORDER BY company ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.FavoriteCompany{}
	for rows.Next() {
		var f models.FavoriteCompany
		if err := rows.Scan(&f.ID, &f.Company, &f.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// AddFavoriteCompany stars a company (idempotent).
func AddFavoriteCompany(ctx context.Context, pool *pgxpool.Pool, company string) error {
	_, err := pool.Exec(ctx, `INSERT INTO favorite_companies (company) VALUES ($1) ON CONFLICT (company) DO NOTHING`, company)
	return err
}

// RemoveFavoriteCompany un-stars a company.
func RemoveFavoriteCompany(ctx context.Context, pool *pgxpool.Pool, company string) error {
	_, err := pool.Exec(ctx, `DELETE FROM favorite_companies WHERE company = $1`, company)
	return err
}
