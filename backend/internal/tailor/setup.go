package tailor

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"
)

// EnsureModel checks whether the given model is already pulled into this
// Ollama instance and, if not, pulls it — streaming progress to the log.
// Keeps the whole stack self-initializing via `docker compose up` alone,
// with nothing to run by hand on the host.
func EnsureModel(ctx context.Context, ollamaURL, model string) error {
	have, err := modelIsPulled(ctx, ollamaURL, model)
	if err != nil {
		return fmt.Errorf("checking ollama models: %w", err)
	}
	if have {
		return nil
	}

	log.Printf("pulling ollama model %s (first run only, can take a few minutes)...", model)
	reqBody, _ := json.Marshal(map[string]any{"model": model, "stream": true})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(ollamaURL, "/")+"/api/pull", bytes.NewReader(reqBody))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("could not reach ollama at %s: %w", ollamaURL, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("ollama pull returned %d: %s", resp.StatusCode, string(body))
	}

	dec := json.NewDecoder(resp.Body)
	lastLog := time.Now()
	for {
		var line struct {
			Status string `json:"status"`
			Error  string `json:"error"`
		}
		if err := dec.Decode(&line); err != nil {
			if err == io.EOF {
				break
			}
			return fmt.Errorf("reading pull progress: %w", err)
		}
		if line.Error != "" {
			return fmt.Errorf("ollama pull: %s", line.Error)
		}
		// Ollama streams one line per chunk downloaded — way too chatty to
		// log every line, so throttle to roughly once every few seconds.
		if time.Since(lastLog) > 3*time.Second {
			log.Printf("ollama pull: %s", line.Status)
			lastLog = time.Now()
		}
	}
	log.Printf("ollama model %s ready", model)
	return nil
}

func modelIsPulled(ctx context.Context, ollamaURL, model string) (bool, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(ollamaURL, "/")+"/api/tags", nil)
	if err != nil {
		return false, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return false, fmt.Errorf("could not reach ollama at %s (is the service up?): %w", ollamaURL, err)
	}
	defer resp.Body.Close()

	var out struct {
		Models []struct {
			Name  string `json:"name"`
			Model string `json:"model"`
		} `json:"models"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return false, err
	}
	for _, m := range out.Models {
		if m.Name == model || m.Model == model {
			return true, nil
		}
	}
	return false, nil
}
