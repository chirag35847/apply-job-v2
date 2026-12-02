package api

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"

	"linkedin-tracker/backend/internal/db"
	"linkedin-tracker/backend/internal/latex"
	"linkedin-tracker/backend/internal/tailor"
)

// approvedResumePathForJob returns the compiled, user-approved tailored
// resume's path for this job, or "" if there isn't one (meaning: leave
// LinkedIn's own default resume selection alone).
func (s *Server) approvedResumePathForJob(jobID string) string {
	s.tailorMu.Lock()
	defer s.tailorMu.Unlock()
	if s.tailorApproved && s.tailorJobID == jobID {
		return s.tailorPDFPath
	}
	return ""
}

type tailorResponse struct {
	JobID      string                `json:"jobId"`
	Summary    string                `json:"summary"`
	Changes    []tailor.LineChange   `json:"changes"`
	Rejected   []tailor.RejectedLine `json:"rejected,omitempty"`
	Compiled   bool                  `json:"compiled"`
	CompileLog string                `json:"compileLog,omitempty"`
	PDFBase64  string                `json:"pdfBase64,omitempty"`
}

func (s *Server) handleApplyTailor(w http.ResponseWriter, r *http.Request) {
	var body struct {
		JobID string `json:"jobId"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.JobID == "" {
		writeError(w, http.StatusBadRequest, "jobId is required")
		return
	}

	job, err := db.GetJobByLinkedInID(r.Context(), s.Pool, body.JobID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if job == nil {
		writeError(w, http.StatusNotFound, "job not found — fetch jobs first")
		return
	}

	resumeTex, _, found, err := db.GetResume(r.Context(), s.Pool)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if !found {
		writeError(w, http.StatusBadRequest, "no resume saved yet — add one in the resume editor first")
		return
	}

	result, err := tailor.Generate(r.Context(), s.OllamaURL, s.OllamaModel, resumeTex, job.Title, job.Company, job.Description)
	if err != nil {
		writeError(w, http.StatusBadGateway, "tailoring failed: "+err.Error())
		return
	}

	s.tailorMu.Lock()
	s.tailorJobID = job.LinkedInJobID
	s.tailorResult = result
	s.tailorApproved = false
	s.tailorPDFPath = ""
	s.tailorMu.Unlock()

	resp := s.compileAndRespond(r, job.LinkedInJobID, result)
	writeJSON(w, http.StatusOK, resp)
}

// handleApplyTailorRetryLine re-asks the model for just one line — either a
// bare retry (try something different from the last suggestion) or guided
// by a short instruction the user typed — and recompiles the preview.
func (s *Server) handleApplyTailorRetryLine(w http.ResponseWriter, r *http.Request) {
	var body struct {
		JobID       string `json:"jobId"`
		Line        int    `json:"line"`
		Instruction string `json:"instruction"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "jobId and line are required")
		return
	}

	s.tailorMu.Lock()
	if s.tailorJobID != body.JobID || s.tailorResult == nil {
		s.tailorMu.Unlock()
		writeError(w, http.StatusConflict, "no tailoring session for this job — run /apply/tailor first")
		return
	}
	result := s.tailorResult
	s.tailorMu.Unlock()

	job, err := db.GetJobByLinkedInID(r.Context(), s.Pool, body.JobID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if job == nil {
		writeError(w, http.StatusNotFound, "job not found")
		return
	}

	if err := tailor.RetryLine(r.Context(), s.OllamaURL, s.OllamaModel, result, body.Line, body.Instruction, job.Title, job.Company, job.Description); err != nil {
		writeError(w, http.StatusBadGateway, "retry failed: "+err.Error())
		return
	}

	s.tailorMu.Lock()
	s.tailorApproved = false // any approval is stale now that content changed
	s.tailorMu.Unlock()

	resp := s.compileAndRespond(r, body.JobID, result)
	writeJSON(w, http.StatusOK, resp)
}

// compileAndRespond compiles result's current tex, stashes the PDF on
// success, and builds the response shape shared by tailor/start and
// tailor/retry-line.
func (s *Server) compileAndRespond(r *http.Request, jobID string, result *tailor.Result) tailorResponse {
	compileResult, err := latex.Compile(r.Context(), result.Tex())
	resp := tailorResponse{
		JobID:    jobID,
		Summary:  result.Summary,
		Changes:  result.Changes,
		Rejected: result.Rejected,
	}
	if err != nil {
		resp.CompileLog = "compile error: " + err.Error()
		return resp
	}
	resp.Compiled = compileResult.OK
	resp.CompileLog = compileResult.Log
	if !compileResult.OK {
		return resp
	}

	if err := os.MkdirAll(s.ResumeDir, 0o755); err != nil {
		resp.Compiled = false
		resp.CompileLog += "\ncould not prepare resume directory: " + err.Error()
		return resp
	}
	pdfPath := filepath.Join(s.ResumeDir, fmt.Sprintf("%s.pdf", jobID))
	if err := os.WriteFile(pdfPath, compileResult.PDF, 0o644); err != nil {
		resp.Compiled = false
		resp.CompileLog += "\ncould not write compiled resume: " + err.Error()
		return resp
	}
	s.tailorMu.Lock()
	s.tailorPDFPath = pdfPath
	s.tailorMu.Unlock()
	resp.PDFBase64 = base64.StdEncoding.EncodeToString(compileResult.PDF)
	return resp
}

// handleApplyTailorApprove marks the most recently tailored resume as
// approved for use on this job's application — the only thing that makes
// the apply engine actually attach it instead of leaving LinkedIn's default.
func (s *Server) handleApplyTailorApprove(w http.ResponseWriter, r *http.Request) {
	var body struct {
		JobID string `json:"jobId"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.JobID == "" {
		writeError(w, http.StatusBadRequest, "jobId is required")
		return
	}

	s.tailorMu.Lock()
	defer s.tailorMu.Unlock()
	if s.tailorJobID != body.JobID || s.tailorResult == nil {
		writeError(w, http.StatusConflict, "no tailored resume is pending review for this job — run /apply/tailor first")
		return
	}
	if s.tailorPDFPath == "" {
		writeError(w, http.StatusConflict, "the tailored resume didn't compile — fix it in the editor or skip tailoring for this application")
		return
	}
	s.tailorApproved = true
	writeJSON(w, http.StatusOK, map[string]string{"status": "approved"})
}

// handleApplyTailorSkip discards the proposed tailoring for this job —
// applying will proceed with whatever resume is already on your LinkedIn
// profile.
func (s *Server) handleApplyTailorSkip(w http.ResponseWriter, r *http.Request) {
	s.tailorMu.Lock()
	s.tailorJobID = ""
	s.tailorResult = nil
	s.tailorApproved = false
	s.tailorPDFPath = ""
	s.tailorMu.Unlock()
	writeJSON(w, http.StatusOK, map[string]string{"status": "skipped"})
}
