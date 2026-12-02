package api

import (
	"net/http"
	"sync"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	"github.com/jackc/pgx/v5/pgxpool"
	"linkedin-tracker/backend/internal/scraper"
	"linkedin-tracker/backend/internal/tailor"
)

// Server bundles the dependencies every handler needs.
type Server struct {
	Pool        *pgxpool.Pool
	Scraper     *scraper.Scraper
	OllamaURL   string
	OllamaModel string
	ResumeDir   string // shared volume also mounted into the browser container

	// applyMu guards the single in-progress Easy Apply session below. Only
	// one can be active at a time — same constraint as the rest of the app,
	// since everything shares the one visible browser tab.
	applyMu     sync.Mutex
	applyActive bool
	applyJobID  string
	pending     *scraper.PendingField

	// tailorMu guards the most recently generated (and possibly approved)
	// tailored resume. Only one at a time, same reasoning — tailoring is
	// always "for the job I'm about to apply to right now".
	tailorMu       sync.Mutex
	tailorJobID    string
	tailorResult   *tailor.Result
	tailorApproved bool
	tailorPDFPath  string
}

// NewRouter wires up every route.
func NewRouter(s *Server, allowedOrigin string) http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)
	r.Use(cors.Handler(cors.Options{
		AllowedOrigins:   []string{allowedOrigin},
		AllowedMethods:   []string{"GET", "POST", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Content-Type"},
		AllowCredentials: true,
	}))

	r.Route("/api", func(r chi.Router) {
		r.Get("/health", s.handleHealth)

		r.Post("/login/start", s.handleLoginStart)
		r.Get("/login/status", s.handleLoginStatus)
		r.Post("/login/logout", s.handleLogout)

		r.Post("/jobs/fetch", s.handleFetchJobs)
		r.Get("/jobs", s.handleListJobs)

		r.Get("/favorites", s.handleListFavorites)
		r.Post("/favorites", s.handleAddFavorite)
		r.Delete("/favorites/{company}", s.handleRemoveFavorite)

		r.Post("/apply/start", s.handleApplyStart)
		r.Post("/apply/answer", s.handleApplyAnswer)
		r.Post("/apply/cancel", s.handleApplyCancel)
		r.Post("/apply/tailor", s.handleApplyTailor)
		r.Post("/apply/tailor/retry-line", s.handleApplyTailorRetryLine)
		r.Post("/apply/tailor/approve", s.handleApplyTailorApprove)
		r.Post("/apply/tailor/skip", s.handleApplyTailorSkip)

		r.Get("/answers", s.handleListAnswers)
		r.Post("/answers", s.handleUpsertAnswer)
		r.Delete("/answers/{id}", s.handleDeleteAnswer)

		r.Get("/resume", s.handleGetResume)
		r.Post("/resume", s.handleSaveResume)
		r.Post("/resume/compile", s.handleCompileResume)
	})

	return r
}
