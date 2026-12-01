package api

import (
	"encoding/json"
	"log"
	"net/http"
	"net/url"
	"strconv"

	"github.com/go-chi/chi/v5"
	"linkedin-tracker/backend/internal/db"
	"linkedin-tracker/backend/internal/models"
	"linkedin-tracker/backend/internal/scraper"
)

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if v != nil {
		_ = json.NewEncoder(w).Encode(v)
	}
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// handleLoginStart points the shared browser tab at LinkedIn's login page.
// The frontend should show the noVNC viewer right after calling this so the
// user can type their credentials (and clear any 2FA/captcha) themselves.
func (s *Server) handleLoginStart(w http.ResponseWriter, r *http.Request) {
	s.Scraper.Lock()
	defer s.Scraper.Unlock()

	if err := s.Scraper.StartLogin(); err != nil {
		writeError(w, http.StatusBadGateway, "could not open login page: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "login page opened"})
}

// handleLoginStatus checks for LinkedIn's session cookie and persists it
// the first time it shows up after a manual login.
func (s *Server) handleLoginStatus(w http.ResponseWriter, r *http.Request) {
	s.Scraper.Lock()
	loggedIn, cookies, err := s.Scraper.IsLoggedIn()
	s.Scraper.Unlock()
	if err != nil {
		writeError(w, http.StatusBadGateway, "could not check login status: "+err.Error())
		return
	}

	if loggedIn {
		stored := scraper.ToStoredCookies(cookies)
		if err := db.SaveSession(r.Context(), s.Pool, stored); err != nil {
			log.Printf("warning: failed to persist session: %v", err)
		}
	}

	writeJSON(w, http.StatusOK, models.LoginStatus{LoggedIn: loggedIn})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if err := db.ClearActiveSession(r.Context(), s.Pool); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "logged out"})
}

// handleFetchJobs triggers one scrape of the recommended-jobs feed. It's
// synchronous and can take a minute or two for a full page of jobs.
func (s *Server) handleFetchJobs(w http.ResponseWriter, r *http.Request) {
	s.applyMu.Lock()
	busy := s.applyActive
	s.applyMu.Unlock()
	if busy {
		writeError(w, http.StatusConflict, "an Easy Apply application is in progress — finish or cancel it first")
		return
	}

	s.Scraper.Lock()
	defer s.Scraper.Unlock()

	loggedIn, _, err := s.Scraper.IsLoggedIn()
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	if !loggedIn {
		writeError(w, http.StatusUnauthorized, "not logged in to LinkedIn yet")
		return
	}

	ctx := r.Context()
	count, err := s.Scraper.FetchRecommendedJobs(ctx, func(j models.Job) error {
		return db.UpsertJob(ctx, s.Pool, j)
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "scrape failed: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"jobsFetched": count})
}

func (s *Server) handleListJobs(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	filter := models.JobFilter{
		Company:       q.Get("company"),
		Keyword:       q.Get("keyword"),
		Location:      q.Get("location"),
		FavoritesOnly: q.Get("favoritesOnly") == "true",
	}
	filter.MinYOE = parseIntPtr(q, "minYoe")
	filter.MaxYOE = parseIntPtr(q, "maxYoe")

	jobs, err := db.ListJobs(r.Context(), s.Pool, filter)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, jobs)
}

func parseIntPtr(q url.Values, key string) *int {
	v := q.Get(key)
	if v == "" {
		return nil
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return nil
	}
	return &n
}

func (s *Server) handleListFavorites(w http.ResponseWriter, r *http.Request) {
	favs, err := db.ListFavoriteCompanies(r.Context(), s.Pool)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, favs)
}

func (s *Server) handleAddFavorite(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Company string `json:"company"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Company == "" {
		writeError(w, http.StatusBadRequest, "company is required")
		return
	}
	if err := db.AddFavoriteCompany(r.Context(), s.Pool, body.Company); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"status": "added"})
}

func (s *Server) handleRemoveFavorite(w http.ResponseWriter, r *http.Request) {
	company := chi.URLParam(r, "company")
	if err := db.RemoveFavoriteCompany(r.Context(), s.Pool, company); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "removed"})
}
