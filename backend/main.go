package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"linkedin-tracker/backend/internal/api"
	"linkedin-tracker/backend/internal/db"
	"linkedin-tracker/backend/internal/scraper"
)

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func main() {
	ctx := context.Background()

	dsn := getenv("DATABASE_URL", "postgres://postgres:postgres@postgres:5432/linkedin_tracker?sslmode=disable")
	cdpURL := getenv("CHROME_CDP_URL", "http://browser:9223")
	port := getenv("PORT", "8080")
	allowedOrigin := getenv("ALLOWED_ORIGIN", "http://localhost:5173")

	log.Println("connecting to postgres...")
	pool, err := connectWithRetry(ctx, dsn)
	if err != nil {
		log.Fatalf("postgres: %v", err)
	}
	defer pool.Close()

	log.Println("running migrations...")
	if err := db.Migrate(ctx, pool); err != nil {
		log.Fatalf("migrate: %v", err)
	}

	log.Println("connecting to browser container...")
	s, err := scraper.Connect(cdpURL)
	if err != nil {
		log.Fatalf("scraper connect: %v", err)
	}
	defer s.Close()

	// Re-inject any previously saved LinkedIn session so a backend/browser
	// restart doesn't force the user to log in again from scratch.
	if cookies, _, err := db.LoadActiveSession(ctx, pool); err != nil {
		log.Printf("warning: could not load saved session: %v", err)
	} else if len(cookies) > 0 {
		log.Println("restoring saved LinkedIn session cookies...")
		if err := s.RestoreCookies(cookies); err != nil {
			log.Printf("warning: could not restore session cookies: %v", err)
		}
	}

	server := &api.Server{Pool: pool, Scraper: s}
	handler := api.NewRouter(server, allowedOrigin)

	log.Printf("listening on :%s (allowed origin: %s)", port, allowedOrigin)
	if err := http.ListenAndServe(":"+port, handler); err != nil {
		log.Fatalf("server: %v", err)
	}
}

// connectWithRetry gives Postgres a chance to finish starting up before the
// backend gives up (docker-compose starts containers in parallel).
func connectWithRetry(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
	var lastErr error
	for i := 0; i < 30; i++ {
		pool, err := db.Connect(ctx, dsn)
		if err == nil {
			return pool, nil
		}
		lastErr = err
		time.Sleep(1 * time.Second)
	}
	return nil, lastErr
}
