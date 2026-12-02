package api

import (
	"encoding/base64"
	"encoding/json"
	"net/http"

	"linkedin-tracker/backend/internal/db"
	"linkedin-tracker/backend/internal/latex"
)

func (s *Server) handleGetResume(w http.ResponseWriter, r *http.Request) {
	content, updatedAt, found, err := db.GetResume(r.Context(), s.Pool)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if !found {
		writeJSON(w, http.StatusOK, map[string]any{"content": "", "found": false})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"content": content, "updatedAt": updatedAt, "found": true})
}

func (s *Server) handleSaveResume(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Content string `json:"content"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Content == "" {
		writeError(w, http.StatusBadRequest, "content is required")
		return
	}
	if err := db.SaveResume(r.Context(), s.Pool, body.Content); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "saved"})
}

// handleCompileResume compiles the given (or, if omitted, the currently
// saved) .tex and returns the PDF as base64 for an inline preview, plus the
// engine's log either way so LaTeX errors are visible immediately.
func (s *Server) handleCompileResume(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Content string `json:"content"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body) // empty body is fine — falls back below

	content := body.Content
	if content == "" {
		saved, _, found, err := db.GetResume(r.Context(), s.Pool)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		if !found {
			writeError(w, http.StatusBadRequest, "no content given and no resume saved yet")
			return
		}
		content = saved
	}

	result, err := latex.Compile(r.Context(), content)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	resp := map[string]any{"ok": result.OK, "log": result.Log}
	if result.OK {
		resp["pdfBase64"] = base64.StdEncoding.EncodeToString(result.PDF)
	}
	writeJSON(w, http.StatusOK, resp)
}
