package scraper

import (
	"context"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/chromedp/cdproto/target"
	"github.com/chromedp/chromedp"
)

// quietEventUnmarshalErrors drops chromedp's internal "could not unmarshal
// event" noise. Real Chrome sends a few CDP event fields (notably cookie
// partition-key shapes) that this pinned, older cdproto doesn't know how to
// decode; chromedp just skips those events and logs about it, constantly,
// which otherwise drowns out logs that matter. Anything else still gets
// logged normally.
func quietEventUnmarshalErrors(format string, args ...interface{}) {
	if strings.Contains(format, "could not unmarshal event") {
		return
	}
	log.Printf(format, args...)
}

// Scraper holds a long-lived connection to the single Chrome tab running in
// the "browser" container. Reusing one tab (rather than spawning a new one
// per request) means the window the user sees over noVNC during login is the
// same one the backend later drives for scraping.
type Scraper struct {
	allocCtx    context.Context
	allocCancel context.CancelFunc
	ctx         context.Context
	cancel      context.CancelFunc

	// mu serializes every action against the shared tab: only one of
	// login/status-check/scrape should be driving the browser at a time.
	mu sync.Mutex
}

// Lock/Unlock let callers (the HTTP handlers) serialize access to the one
// shared browser tab across the whole lifetime of a request.
func (s *Scraper) Lock()   { s.mu.Lock() }
func (s *Scraper) Unlock() { s.mu.Unlock() }

// Connect attaches to the remote Chrome instance's DevTools endpoint.
// cdpHTTPURL looks like "http://browser:9223" (the relay port — see
// browser/start.sh for why Chrome's own loopback-only port isn't used
// directly). chromedp resolves that hostname to a real IP and uses it
// consistently for both the TCP dial and the "Host" header chromedp's own
// DevTools-DNS-rebinding check requires (see chromedp's forceIP/modifyURL),
// so no extra workaround is needed here beyond waiting for it to come up.
func Connect(cdpHTTPURL string) (*Scraper, error) {
	allocCtx, allocCancel := chromedp.NewRemoteAllocator(context.Background(), cdpHTTPURL)

	// chromedp.Targets requires a context built via NewContext (it needs the
	// bookkeeping that attaches, not the bare allocator context), so we spin
	// up a throwaway one purely to list what's open — this doesn't create a
	// new tab on its own, since listing targets is a browser-level command
	// that doesn't require one to be attached.
	var targets []*target.Info
	var lastErr error
	for i := 0; i < 60; i++ {
		discCtx, discCancel := chromedp.NewContext(allocCtx)
		callCtx, callCancel := context.WithTimeout(discCtx, 5*time.Second)
		t, err := chromedp.Targets(callCtx)
		callCancel()
		discCancel()
		if err == nil {
			targets = t
			lastErr = nil
			break
		}
		lastErr = err
		time.Sleep(1 * time.Second)
	}
	if lastErr != nil {
		allocCancel()
		return nil, fmt.Errorf("could not reach chrome devtools at %s: %w", cdpHTTPURL, lastErr)
	}

	var ctx context.Context
	var cancel context.CancelFunc
	if pt := findPageTarget(targets); pt != nil {
		ctx, cancel = chromedp.NewContext(allocCtx, chromedp.WithTargetID(pt.TargetID), chromedp.WithErrorf(quietEventUnmarshalErrors))
	} else {
		ctx, cancel = chromedp.NewContext(allocCtx, chromedp.WithErrorf(quietEventUnmarshalErrors))
	}

	if err := chromedp.Run(ctx); err != nil {
		cancel()
		allocCancel()
		return nil, fmt.Errorf("attach to tab: %w", err)
	}

	return &Scraper{allocCtx: allocCtx, allocCancel: allocCancel, ctx: ctx, cancel: cancel}, nil
}

func (s *Scraper) Close() {
	s.cancel()
	s.allocCancel()
}

func findPageTarget(targets []*target.Info) *target.Info {
	for _, t := range targets {
		if t.Type == "page" {
			return t
		}
	}
	return nil
}
