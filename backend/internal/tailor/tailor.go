// Package tailor asks a local Ollama model for conservative, line-level
// edits to a resume's .tex source given a target job description. Editing
// at the granularity of whole lines (rather than arbitrary substrings)
// means we always know exactly which original line an edit replaces — no
// "does this text appear verbatim?" guessing — which makes the resulting
// diff trivial to compute and each line independently retryable.
package tailor

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// LineChange is one line that got replaced.
type LineChange struct {
	Line    int    `json:"line"` // index into the resume's lines, 0-based
	OldText string `json:"oldText"`
	NewText string `json:"newText"`
}

// RejectedLine is a proposed edit that didn't pass validation.
type RejectedLine struct {
	Line    int    `json:"line"`
	NewText string `json:"newText"`
	Reason  string `json:"reason"`
}

// Result holds the current state of a tailoring session: the untouched
// original lines (always kept around so a retry can ground itself in the
// real source rather than compounding drift across repeated edits), the
// current lines (original with accepted changes applied), and the changes
// themselves.
type Result struct {
	OriginalLines []string
	TexLines      []string
	Changes       []LineChange
	Rejected      []RejectedLine
	Summary       string
}

// Tex re-joins the current lines back into a single .tex source.
func (r *Result) Tex() string {
	return strings.Join(r.TexLines, "\n")
}

type lineEdit struct {
	Line    int    `json:"line"`
	NewText string `json:"newText"`
}

type modelResponse struct {
	Edits   []lineEdit `json:"edits"`
	Summary string     `json:"summary"`
}

const systemPrompt = `You are helping tailor a LaTeX resume to better match one job description, without ever fabricating experience.

You will be shown the resume as numbered lines. Each editable line is one resume bullet. You may ONLY propose a replacement for a line that:
- Adds a synonym/alternate name for a technology, tool, or skill ALREADY present in that line, where the job description uses different wording for the same thing (e.g. line says "Go", JD says "Golang" -> change to mention "Go (Golang)").
- Lightly rewords the line for emphasis or clarity, without changing its factual meaning.
- Adds a keyword synonym to a skills line ONLY if it's a clear variant of something already listed there.

You must NEVER:
- Invent a new technology, tool, metric, achievement, role, or responsibility not already present in that line.
- Change any factual detail: dates, job titles, company names, numbers, percentages.
- Change the number of curly braces { and } in the line, or remove/add LaTeX commands — only change the human-readable words.
- Propose a line number that wasn't shown to you.

Respond with ONLY a JSON object, no other text, in exactly this shape:
{"edits": [{"line": <line number>, "newText": "<the full replacement line, LaTeX commands intact>"}], "summary": "<one sentence describing what you changed and why, or that nothing safe was found>"}

If there is nothing safe to change, respond with {"edits": [], "summary": "No safe keyword additions found."}`

// Generate asks the model for line-level edits and applies the ones that
// pass validation (editable line, brace count unchanged).
func Generate(ctx context.Context, ollamaURL, model, resumeTex, jobTitle, company, jobDescription string) (*Result, error) {
	lines := strings.Split(resumeTex, "\n")
	candidates := candidateLines(lines)

	prompt := buildPrompt(jobTitle, company, jobDescription, lines, candidates)
	raw, err := callOllama(ctx, ollamaURL, model, prompt)
	if err != nil {
		return nil, err
	}
	log.Printf("tailor: model raw response (%d chars): %s", len(raw), truncateForLog(raw, 2000))

	resp, err := parseModelResponse(raw)
	if err != nil {
		return nil, fmt.Errorf("model didn't return usable JSON: %w", err)
	}

	result := &Result{
		OriginalLines: append([]string{}, lines...),
		TexLines:      append([]string{}, lines...),
		Summary:       resp.Summary,
	}
	candidateSet := make(map[int]bool, len(candidates))
	for _, i := range candidates {
		candidateSet[i] = true
	}

	for _, e := range resp.Edits {
		applyLineEdit(result, e, candidateSet)
	}
	if strings.TrimSpace(result.Summary) == "" {
		// Small models frequently omit this field despite being asked for
		// it; synthesize something useful rather than show a blank line.
		if len(result.Changes) == 0 {
			result.Summary = "No safe keyword changes found."
		} else {
			result.Summary = fmt.Sprintf("Found %d line(s) with safe keyword/phrasing tweaks.", len(result.Changes))
		}
	}
	return result, nil
}

// RetryLine asks the model for a fresh alternative for a single line,
// optionally guided by a user instruction, and applies it if valid.
// Grounded in the line's ORIGINAL text, not whatever the last suggestion
// was, so repeated retries don't compound drift away from the source.
func RetryLine(ctx context.Context, ollamaURL, model string, result *Result, line int, instruction, jobTitle, company, jobDescription string) error {
	if line < 0 || line >= len(result.OriginalLines) {
		return fmt.Errorf("line %d out of range", line)
	}
	original := result.OriginalLines[line]
	previous := result.TexLines[line]

	guidance := "Propose a different alternative phrasing than the previous suggestion."
	if strings.TrimSpace(instruction) != "" {
		guidance = "The user has this specific request for this line: " + instruction
	}

	prompt := fmt.Sprintf(`%s

This is a single-line retry, not the full resume. Apply the same rules as before to just this one line.

--- JOB TITLE ---
%s

--- COMPANY ---
%s

--- JOB DESCRIPTION (may be truncated) ---
%s

--- ORIGINAL LINE ---
%s

--- PREVIOUS SUGGESTION ---
%s

--- INSTRUCTION ---
%s

Respond with ONLY JSON: {"newText": "<replacement line>"}`,
		systemPrompt, jobTitle, company, truncate(jobDescription, 4000), original, previous, guidance)

	raw, err := callOllama(ctx, ollamaURL, model, prompt)
	if err != nil {
		return err
	}
	log.Printf("tailor: retry-line raw response (%d chars): %s", len(raw), truncateForLog(raw, 1000))

	var resp struct {
		NewText string `json:"newText"`
	}
	start := strings.Index(raw, "{")
	end := strings.LastIndex(raw, "}")
	if start == -1 || end == -1 || end < start {
		return fmt.Errorf("model didn't return usable JSON")
	}
	if err := json.Unmarshal([]byte(raw[start:end+1]), &resp); err != nil {
		return fmt.Errorf("invalid JSON from model: %w", err)
	}

	candidateSet := map[int]bool{line: true}
	applyLineEdit(result, lineEdit{Line: line, NewText: resp.NewText}, candidateSet)
	return nil
}

// applyLineEdit validates one proposed edit and, if it passes, applies it
// to result (replacing any prior change recorded for the same line).
func applyLineEdit(result *Result, e lineEdit, candidateSet map[int]bool) {
	if !candidateSet[e.Line] {
		result.Rejected = append(result.Rejected, RejectedLine{e.Line, e.NewText, "not an editable line"})
		return
	}
	if e.Line < 0 || e.Line >= len(result.TexLines) {
		result.Rejected = append(result.Rejected, RejectedLine{e.Line, e.NewText, "line number out of range"})
		return
	}
	original := result.OriginalLines[e.Line]
	if strings.TrimSpace(e.NewText) == "" {
		result.Rejected = append(result.Rejected, RejectedLine{e.Line, e.NewText, "empty replacement"})
		return
	}
	// The model frequently just echoes a line back with its leading
	// whitespace normalized — not a real edit. Treat that as a no-op rather
	// than a change, so the diff isn't full of cosmetic noise and the
	// original formatting is preserved exactly where nothing really changed.
	if strings.TrimSpace(original) == strings.TrimSpace(e.NewText) {
		return
	}
	if !bracesBalanced(original, e.NewText) {
		result.Rejected = append(result.Rejected, RejectedLine{e.Line, e.NewText, "would change the LaTeX brace structure"})
		return
	}
	// Small models can drift on longer generations and occasionally produce
	// a "replacement" that's actually unrelated content from elsewhere in
	// the resume (observed: a line about RBAC replaced with one about load
	// times, from a different bullet entirely) — not a fabrication exactly,
	// but silent content corruption, which matters just as much here.
	// Require the new text to still share most of the original's
	// distinctive words before accepting it as a genuine reword.
	if !sharesEnoughContent(original, e.NewText) {
		result.Rejected = append(result.Rejected, RejectedLine{e.Line, e.NewText, "too different from the original line — looks like drift, not a reword"})
		return
	}

	old := result.TexLines[e.Line]
	result.TexLines[e.Line] = e.NewText

	// Replace any existing recorded change for this line rather than
	// stacking a second entry for it.
	for i, c := range result.Changes {
		if c.Line == e.Line {
			result.Changes[i] = LineChange{Line: e.Line, OldText: result.OriginalLines[e.Line], NewText: e.NewText}
			return
		}
	}
	if old != e.NewText {
		result.Changes = append(result.Changes, LineChange{Line: e.Line, OldText: original, NewText: e.NewText})
	}
}

// bracesBalanced requires the replacement to have the same number of { and
// } as the original line — a cheap but effective guard against an edit
// that would corrupt the surrounding LaTeX structure.
func bracesBalanced(original, replacement string) bool {
	return strings.Count(original, "{") == strings.Count(replacement, "{") &&
		strings.Count(original, "}") == strings.Count(replacement, "}")
}

var wordRe = regexp.MustCompile(`[a-z0-9]+`)

// sharesEnoughContent requires most of the original line's distinctive
// words (4+ letters, so "the"/"and"/LaTeX noise doesn't dominate the count)
// to still appear in the replacement — a legitimate reword changes a few
// words, it doesn't replace the sentence wholesale.
func sharesEnoughContent(original, replacement string) bool {
	origWords := significantWords(original)
	if len(origWords) == 0 {
		return true // nothing distinctive to check against (e.g. a very short line)
	}
	newWords := significantWords(replacement)
	newSet := make(map[string]bool, len(newWords))
	for _, w := range newWords {
		newSet[w] = true
	}
	matched := 0
	for _, w := range origWords {
		if newSet[w] {
			matched++
		}
	}
	const minOverlap = 0.6
	return float64(matched)/float64(len(origWords)) >= minOverlap
}

func significantWords(s string) []string {
	plain := contentFallbackRe.ReplaceAllString(s, " ")
	var out []string
	for _, w := range wordRe.FindAllString(strings.ToLower(plain), -1) {
		if len(w) >= 4 {
			out = append(out, w)
		}
	}
	return out
}

// resumeItemRe matches this template's bullet-wrapping command — the
// dominant case for "this line is editable content". contentFallbackRe
// catches other plausibly-prose lines generically, for templates that
// don't use \resumeItem.
var contentFallbackRe = regexp.MustCompile(`\\[a-zA-Z]+(\{[^{}]*\})?`)

// candidateLines returns the indices of lines safe to propose edits for:
// resume bullets, not section headers, dates, company names, or raw LaTeX
// scaffolding (which would risk altering a factual detail or breaking
// structure instead of just rewording).
func candidateLines(lines []string) []int {
	var out []int
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "%") {
			continue
		}
		if strings.Contains(line, `\resumeItem{`) || strings.Contains(line, `\resumeItem {`) {
			out = append(out, i)
			continue
		}
		// Never headers/dates/company lines: \resumeSubheading,
		// \resumeProjectHeading, \section, and bare structural commands.
		if strings.Contains(line, `\resumeSubheading`) || strings.Contains(line, `\resumeProjectHeading`) ||
			strings.Contains(line, `\section{`) || strings.Contains(line, `\resumeSubHeadingList`) ||
			strings.Contains(line, `\resumeItemList`) {
			continue
		}
		stripped := strings.TrimSpace(contentFallbackRe.ReplaceAllString(line, ""))
		if len(stripped) >= 20 {
			out = append(out, i)
		}
	}
	return out
}

func buildPrompt(jobTitle, company, jobDescription string, lines []string, candidates []int) string {
	candidateSet := make(map[int]bool, len(candidates))
	for _, i := range candidates {
		candidateSet[i] = true
	}
	var b strings.Builder
	for i, line := range lines {
		if !candidateSet[i] {
			continue
		}
		b.WriteString("L")
		b.WriteString(strconv.Itoa(i))
		b.WriteString(": ")
		b.WriteString(line)
		b.WriteString("\n")
	}

	return fmt.Sprintf(`%s

--- JOB TITLE ---
%s

--- COMPANY ---
%s

--- JOB DESCRIPTION ---
%s

--- EDITABLE RESUME LINES ---
%s`, systemPrompt, jobTitle, company, truncate(jobDescription, 4000), b.String())
}

type ollamaGenerateRequest struct {
	Model  string `json:"model"`
	Prompt string `json:"prompt"`
	Stream bool   `json:"stream"`
	Format string `json:"format"`
}

type ollamaGenerateResponse struct {
	Response string `json:"response"`
}

func callOllama(ctx context.Context, ollamaURL, model, prompt string) (string, error) {
	reqBody, err := json.Marshal(ollamaGenerateRequest{
		Model:  model,
		Prompt: prompt,
		Stream: false,
		Format: "json",
	})
	if err != nil {
		return "", err
	}

	runCtx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()

	req, err := http.NewRequestWithContext(runCtx, http.MethodPost, strings.TrimRight(ollamaURL, "/")+"/api/generate", bytes.NewReader(reqBody))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("could not reach Ollama at %s (is the model pulled and the server up?): %w", ollamaURL, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		var body bytes.Buffer
		body.ReadFrom(resp.Body)
		return "", fmt.Errorf("ollama returned %d: %s", resp.StatusCode, body.String())
	}

	var out ollamaGenerateResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return "", fmt.Errorf("decode ollama response: %w", err)
	}
	return out.Response, nil
}

// parseModelResponse is lenient about the model wrapping its JSON in extra
// text despite being asked not to — small models sometimes do this anyway.
func parseModelResponse(raw string) (*modelResponse, error) {
	start := strings.Index(raw, "{")
	end := strings.LastIndex(raw, "}")
	if start == -1 || end == -1 || end < start {
		return nil, fmt.Errorf("no JSON object found in model output: %s", raw)
	}
	var resp modelResponse
	if err := json.Unmarshal([]byte(raw[start:end+1]), &resp); err != nil {
		return nil, fmt.Errorf("invalid JSON from model: %w", err)
	}
	return &resp, nil
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}

func truncateForLog(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "...(truncated)"
}
