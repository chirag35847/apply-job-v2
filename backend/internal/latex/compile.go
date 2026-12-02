// Package latex compiles .tex source to PDF via tectonic, a self-contained
// LaTeX engine (fetches packages on demand instead of needing a multi-GB
// texlive install) baked into the backend image.
package latex

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

// Result is what Compile produces: either a PDF, or (on failure) the
// engine's log so the caller can show the user what went wrong.
type Result struct {
	PDF []byte
	Log string
	OK  bool
}

// Compile renders tex to a PDF in a throwaway temp directory. Safe to call
// concurrently — each call gets its own directory.
func Compile(ctx context.Context, tex string) (*Result, error) {
	dir, err := os.MkdirTemp("", "resume-compile-*")
	if err != nil {
		return nil, fmt.Errorf("create temp dir: %w", err)
	}
	defer os.RemoveAll(dir)

	texPath := filepath.Join(dir, "resume.tex")
	if err := os.WriteFile(texPath, []byte(tex), 0o644); err != nil {
		return nil, fmt.Errorf("write tex: %w", err)
	}

	// The build-time pre-warm (see Dockerfile) means this is near-instant in
	// the common case; the generous cap is headroom for a resume that pulls
	// in a package the pre-warm didn't, which falls back to a network fetch.
	runCtx, cancel := context.WithTimeout(ctx, 150*time.Second)
	defer cancel()

	cmd := exec.CommandContext(runCtx, "tectonic", "resume.tex")
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	log := string(out)
	if err != nil {
		return &Result{Log: log, OK: false}, nil
	}

	pdf, err := os.ReadFile(filepath.Join(dir, "resume.pdf"))
	if err != nil {
		return &Result{Log: log + "\n(tectonic reported success but no PDF was found)", OK: false}, nil
	}
	return &Result{PDF: pdf, Log: log, OK: true}, nil
}
