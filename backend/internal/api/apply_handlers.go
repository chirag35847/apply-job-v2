package api

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"linkedin-tracker/backend/internal/db"
	"linkedin-tracker/backend/internal/models"
	"linkedin-tracker/backend/internal/scraper"
)

// dbLookup adapts db.GetSavedAnswer into the scraper.AnswerLookup shape the
// apply engine calls while scanning a form.
func (s *Server) dbLookup(ctx context.Context, key string) (string, bool, error) {
	a, err := db.GetSavedAnswer(ctx, s.Pool, key)
	if err != nil {
		return "", false, err
	}
	if a == nil {
		return "", false, nil
	}
	return a.AnswerValue, true, nil
}

// handleApplyStart begins an Easy Apply flow for one job: opens its page,
// clicks Easy Apply, and auto-fills from saved answers until it hits an
// unanswered question or the final review/submit step.
func (s *Server) handleApplyStart(w http.ResponseWriter, r *http.Request) {
	var body struct {
		JobID string `json:"jobId"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.JobID == "" {
		writeError(w, http.StatusBadRequest, "jobId is required")
		return
	}

	s.applyMu.Lock()
	if s.applyActive {
		s.applyMu.Unlock()
		writeError(w, http.StatusConflict, "an application is already in progress")
		return
	}
	s.applyActive = true
	s.applyJobID = body.JobID
	s.applyMu.Unlock()

	job, err := db.GetJobByLinkedInID(r.Context(), s.Pool, body.JobID)
	if err != nil {
		s.clearApplySession()
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if job == nil {
		s.clearApplySession()
		writeError(w, http.StatusNotFound, "job not found — fetch jobs first")
		return
	}

	resumePath := s.approvedResumePathForJob(job.LinkedInJobID)

	s.Scraper.Lock()
	status, pending, err := s.Scraper.StartApply(job.LinkedInJobID, job.JobURL, resumePath, s.dbLookup)
	s.Scraper.Unlock()
	if err != nil {
		s.clearApplySession()
		writeError(w, http.StatusInternalServerError, "apply failed: "+err.Error())
		return
	}

	s.storePendingOrClear(status, pending)
	writeJSON(w, http.StatusOK, status)
}

// handleApplyAnswer saves the answer to whichever question handleApplyStart
// (or a previous handleApplyAnswer) most recently stopped on, fills it into
// the open form, and keeps auto-filling from there.
func (s *Server) handleApplyAnswer(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Key   string `json:"key"`
		Label string `json:"label"`
		Value string `json:"value"`
		Save  bool   `json:"save"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Key == "" {
		writeError(w, http.StatusBadRequest, "key and value are required")
		return
	}

	s.applyMu.Lock()
	if !s.applyActive || s.pending == nil {
		s.applyMu.Unlock()
		writeError(w, http.StatusConflict, "no application is waiting on an answer right now")
		return
	}
	jobID := s.applyJobID
	field := *s.pending
	s.applyMu.Unlock()

	if body.Save {
		if err := db.UpsertSavedAnswer(r.Context(), s.Pool, body.Key, body.Label, field.FieldType, body.Value); err != nil {
			writeError(w, http.StatusInternalServerError, "could not save answer: "+err.Error())
			return
		}
	}

	resumePath := s.approvedResumePathForJob(jobID)

	s.Scraper.Lock()
	status, pending, err := s.Scraper.ContinueApply(jobID, field, body.Value, resumePath, s.dbLookup)
	s.Scraper.Unlock()
	if err != nil {
		s.clearApplySession()
		writeError(w, http.StatusInternalServerError, "apply failed: "+err.Error())
		return
	}

	s.storePendingOrClear(status, pending)
	writeJSON(w, http.StatusOK, status)
}

// handleApplyCancel closes the Easy Apply modal without submitting and
// frees up the shared browser tab for other actions.
func (s *Server) handleApplyCancel(w http.ResponseWriter, r *http.Request) {
	s.Scraper.Lock()
	err := s.Scraper.CancelApply(r.Context())
	s.Scraper.Unlock()
	s.clearApplySession()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "cancelled"})
}

// storePendingOrClear updates session state from an ApplyStatus: keeps the
// session open (and remembers the pending field) only while still waiting
// on an answer, and frees it up for any other status (done, error, ready
// to submit, not an Easy Apply job).
func (s *Server) storePendingOrClear(status *models.ApplyStatus, pending *scraper.PendingField) {
	if status.Status == "needs_answer" && pending != nil {
		s.applyMu.Lock()
		s.pending = pending
		s.applyMu.Unlock()
		return
	}
	s.clearApplySession()
}

func (s *Server) clearApplySession() {
	s.applyMu.Lock()
	s.applyActive = false
	s.applyJobID = ""
	s.pending = nil
	s.applyMu.Unlock()
}

func (s *Server) handleListAnswers(w http.ResponseWriter, r *http.Request) {
	answers, err := db.ListSavedAnswers(r.Context(), s.Pool)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, answers)
}

// handleUpsertAnswer lets the user pre-seed or edit a saved answer directly
// from the "Saved Answers" section, without needing to hit it during an
// actual application first.
func (s *Server) handleUpsertAnswer(w http.ResponseWriter, r *http.Request) {
	var body struct {
		QuestionLabel string `json:"questionLabel"`
		FieldType     string `json:"fieldType"`
		AnswerValue   string `json:"answerValue"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.QuestionLabel == "" || body.AnswerValue == "" {
		writeError(w, http.StatusBadRequest, "questionLabel and answerValue are required")
		return
	}
	fieldType := body.FieldType
	if fieldType == "" {
		fieldType = "text"
	}
	key := scraper.NormalizeQuestionKey(body.QuestionLabel)
	if key == "" {
		writeError(w, http.StatusBadRequest, "questionLabel must contain some text")
		return
	}
	if err := db.UpsertSavedAnswer(r.Context(), s.Pool, key, body.QuestionLabel, fieldType, body.AnswerValue); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"status": "saved"})
}

func (s *Server) handleDeleteAnswer(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid id")
		return
	}
	if err := db.DeleteSavedAnswer(r.Context(), s.Pool, id); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "removed"})
}
