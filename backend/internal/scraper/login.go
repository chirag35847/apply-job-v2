package scraper

import (
	"context"
	"encoding/json"
	"time"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/chromedp"
	"github.com/mailru/easyjson/jlexer"
	"linkedin-tracker/backend/internal/db"
)

const loginURL = "https://www.linkedin.com/login"

// StartLogin navigates the shared tab to LinkedIn's login page. The actual
// credential entry (and any 2FA/captcha) happens by hand, by the user, via
// the noVNC viewer embedded in the frontend — we never touch or store the
// LinkedIn password ourselves.
func (s *Scraper) StartLogin() error {
	ctx, cancel := context.WithTimeout(s.ctx, 30*time.Second)
	defer cancel()
	return chromedp.Run(ctx, chromedp.Navigate(loginURL))
}

// Cookie is our own minimal shape for a browser cookie. We decode CDP's
// Network.getCookies response into this ourselves (see getCookiesRaw)
// instead of using cdproto's generated network.Cookie type, because real
// Chrome's "partitionKey" field has changed shape since this pinned,
// older cdproto was generated, which otherwise breaks its strict
// easyjson-based unmarshaling. We only need a handful of fields anyway.
type Cookie struct {
	Name     string  `json:"name"`
	Value    string  `json:"value"`
	Domain   string  `json:"domain"`
	Path     string  `json:"path"`
	Expires  float64 `json:"expires"`
	HTTPOnly bool    `json:"httpOnly"`
	Secure   bool    `json:"secure"`
}

// rawCapture implements easyjson.Unmarshaler by grabbing the raw JSON bytes
// of a CDP response without decoding them, so we can re-decode with the
// standard library's lenient, unknown-field-tolerant json.Unmarshal instead.
type rawCapture struct{ data []byte }

func (r *rawCapture) UnmarshalEasyJSON(l *jlexer.Lexer) { r.data = l.Raw() }

func getCookiesRaw(ctx context.Context, urls []string) ([]Cookie, error) {
	params := network.GetCookies().WithUrls(urls)
	var raw rawCapture
	if err := cdp.Execute(ctx, network.CommandGetCookies, params, &raw); err != nil {
		return nil, err
	}
	var parsed struct {
		Cookies []Cookie `json:"cookies"`
	}
	if err := json.Unmarshal(raw.data, &parsed); err != nil {
		return nil, err
	}
	return parsed.Cookies, nil
}

// IsLoggedIn checks the current cookie jar on the shared tab for LinkedIn's
// session cookie ("li_at"). If present, we consider the session active.
func (s *Scraper) IsLoggedIn() (bool, []Cookie, error) {
	ctx, cancel := context.WithTimeout(s.ctx, 15*time.Second)
	defer cancel()

	var cookies []Cookie
	err := chromedp.Run(ctx, chromedp.ActionFunc(func(ctx context.Context) error {
		cs, err := getCookiesRaw(ctx, []string{"https://www.linkedin.com"})
		if err != nil {
			return err
		}
		cookies = cs
		return nil
	}))
	if err != nil {
		return false, nil, err
	}

	for _, c := range cookies {
		if c.Name == "li_at" && c.Value != "" {
			return true, cookies, nil
		}
	}
	return false, cookies, nil
}

// ToStoredCookies converts our cookie shape into the storage shape so the
// caller can persist it via db.SaveSession.
func ToStoredCookies(cookies []Cookie) []db.StoredCookie {
	out := make([]db.StoredCookie, 0, len(cookies))
	for _, c := range cookies {
		out = append(out, db.StoredCookie{
			Name:     c.Name,
			Value:    c.Value,
			Domain:   c.Domain,
			Path:     c.Path,
			Expires:  c.Expires,
			HTTPOnly: c.HTTPOnly,
			Secure:   c.Secure,
		})
	}
	return out
}

// RestoreCookies re-injects a previously saved cookie jar into the browser
// (used at backend startup so a prior login survives a restart).
func (s *Scraper) RestoreCookies(stored []db.StoredCookie) error {
	if len(stored) == 0 {
		return nil
	}
	ctx, cancel := context.WithTimeout(s.ctx, 15*time.Second)
	defer cancel()

	return chromedp.Run(ctx, chromedp.ActionFunc(func(ctx context.Context) error {
		for _, c := range stored {
			params := network.SetCookie(c.Name, c.Value).
				WithDomain(c.Domain).
				WithPath(c.Path).
				WithHTTPOnly(c.HTTPOnly).
				WithSecure(c.Secure)
			if c.Expires > 0 {
				t := cdp.TimeSinceEpoch(time.Unix(int64(c.Expires), 0))
				params = params.WithExpires(&t)
			}
			if err := params.Do(ctx); err != nil {
				return err
			}
		}
		return nil
	}))
}
