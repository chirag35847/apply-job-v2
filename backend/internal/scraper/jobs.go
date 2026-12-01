package scraper

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/chromedp/chromedp"
	"linkedin-tracker/backend/internal/models"
)

// LinkedIn's visual markup is built from hashed, per-deploy utility classes
// (no stable "job-card" style class names survive a rebuild), so scraping by
// CSS selector is a dead end here. What *is* stable: the "currentJobId"
// query parameter LinkedIn's own card links carry, a job's own canonical
// https://www.linkedin.com/jobs/view/<id>/ page, and that page's
// accessibility attributes (aria-label) and <title>, which are generated
// for screen readers/SEO rather than styling and change far less often.

const jobsHomeURL = "https://www.linkedin.com/jobs/"

// maxJobsPerFetch bounds how many job detail pages we visit in one run, both
// to keep runtime reasonable and to avoid hammering LinkedIn.
const maxJobsPerFetch = 40

var currentJobIDRe = regexp.MustCompile(`[?&]currentJobId=(\d+)`)

// FetchRecommendedJobs scrapes LinkedIn's personalized job recommendations:
// it loads linkedin.com/jobs/, pulls every job id referenced by a card link
// on that page, then visits each job's own page for the full description,
// inferring years-of-experience when LinkedIn doesn't state it explicitly.
// Every job found is upserted into Postgres; the count of jobs touched is
// returned.
func (s *Scraper) FetchRecommendedJobs(ctx context.Context, upsert func(models.Job) error) (int, error) {
	runCtx, cancel := context.WithTimeout(s.ctx, 5*time.Minute)
	defer cancel()

	ids, err := s.discoverJobIDs(runCtx)
	if err != nil {
		return 0, fmt.Errorf("discover job ids: %w", err)
	}

	count := 0
	for i, id := range ids {
		if i >= maxJobsPerFetch {
			break
		}
		job, err := s.fetchJobDetail(runCtx, id)
		if err != nil {
			// Keep going on a single job failing (rate limit on that one
			// page, unexpected layout, etc.) rather than losing the whole run.
			continue
		}
		if err := upsert(job); err != nil {
			return count, fmt.Errorf("save job %s: %w", id, err)
		}
		count++
		// Small human-like pause between page visits.
		time.Sleep(800 * time.Millisecond)
	}

	return count, nil
}

// discoverJobIDs loads the jobs home page (which surfaces LinkedIn's "Jobs
// based on your preferences" / "more likely to hear back" recommendations)
// and extracts every distinct job id referenced by a card's link.
func (s *Scraper) discoverJobIDs(ctx context.Context) ([]string, error) {
	if err := chromedp.Run(ctx, chromedp.Navigate(jobsHomeURL)); err != nil {
		return nil, err
	}
	// Let the SPA render the recommendation modules.
	if err := chromedp.Run(ctx, chromedp.Sleep(5*time.Second)); err != nil {
		return nil, err
	}

	var hrefs []string
	js := `Array.from(document.querySelectorAll('a[href]')).map(a => a.getAttribute('href'));`
	if err := chromedp.Run(ctx, chromedp.Evaluate(js, &hrefs)); err != nil {
		return nil, err
	}

	seen := map[string]bool{}
	var ids []string
	for _, href := range hrefs {
		m := currentJobIDRe.FindStringSubmatch(href)
		if m == nil {
			continue
		}
		id := m[1]
		if !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	return ids, nil
}

var (
	workModeWords     = []string{"On-site", "Hybrid", "Remote"}
	employmentWords   = []string{"Full-time", "Part-time", "Contract", "Internship", "Temporary", "Volunteer"}
	descriptionStopAt = []string{
		"\nPeople also viewed",
		"\nSimilar jobs",
		"\nSet alert for similar jobs",
		"\nSalary insights",
	}
)

// waitForJobDetailReady polls the page instead of sleeping a fixed amount,
// since different postings' detail panes (and especially the apply button,
// which renders as a separate, sometimes-slower async component) finish
// hydrating at noticeably different speeds. It waits for both the
// description body and an apply control to be present, up to a cap, and
// otherwise just proceeds best-effort so one slow page can't hang the run.
func waitForJobDetailReady(ctx context.Context) error {
	const (
		maxWait      = 10 * time.Second
		pollInterval = 500 * time.Millisecond
	)
	js := `document.body.innerText.includes('About the job') &&
		Array.from(document.querySelectorAll('button, a')).some(el =>
			/apply/i.test(el.textContent) || /apply/i.test(el.getAttribute('aria-label') || ''))`

	deadline := time.Now().Add(maxWait)
	for {
		var ready bool
		if err := chromedp.Run(ctx, chromedp.Evaluate(js, &ready)); err != nil {
			return err
		}
		if ready || time.Now().After(deadline) {
			return nil
		}
		time.Sleep(pollInterval)
	}
}

// fetchJobDetail visits a single job's own canonical page and parses it out
// of the page's plain visible text plus two accessibility hooks — a
// "Company, <name>." aria-label and the <title> tag — rather than any CSS
// class, since LinkedIn's class names are hashed per build and carry no
// stable meaning.
func (s *Scraper) fetchJobDetail(ctx context.Context, id string) (models.Job, error) {
	url := fmt.Sprintf("https://www.linkedin.com/jobs/view/%s/", id)

	if err := chromedp.Run(ctx, chromedp.Navigate(url)); err != nil {
		return models.Job{}, err
	}
	if err := waitForJobDetailReady(ctx); err != nil {
		return models.Job{}, err
	}

	var pageTitle, bodyText, companyAria string
	var easyApply bool
	err := chromedp.Run(ctx,
		chromedp.Title(&pageTitle),
		chromedp.Evaluate(`document.body.innerText`, &bodyText),
		chromedp.Evaluate(
			`(function(){const a=document.querySelector('a[aria-label^="Company,"]'); return a?a.getAttribute('aria-label'):'';})()`,
			&companyAria,
		),
		// "Easy Apply" jobs render their apply control as a <button> with
		// that text/aria-label; jobs that redirect to the company's own
		// site render it as an <a> ("Apply on company website") instead —
		// scoping to buttons avoids false positives from the word "Apply"
		// elsewhere on the page (description text, similar-jobs links).
		chromedp.Evaluate(
			`Array.from(document.querySelectorAll('button')).some(b =>
				(b.getAttribute('aria-label')||'').includes('Easy Apply') || b.textContent.includes('Easy Apply')
			)`,
			&easyApply,
		),
	)
	if err != nil {
		return models.Job{}, err
	}

	title, companyFromTitle := splitPageTitle(pageTitle)
	company := companyFromAria(companyAria)
	if company == "" {
		company = companyFromTitle
	}

	location, postedText := extractLocationAndPosted(bodyText)
	employmentType := firstMatchingLine(bodyText, employmentWords)
	workMode := firstMatchingLine(bodyText, workModeWords)
	description := extractDescription(bodyText)

	yoeMin, yoeMax, explicit := ExtractYOE(title)
	if !explicit {
		yoeMin, yoeMax, explicit = ExtractYOE(description)
	}

	job := models.Job{
		LinkedInJobID: id,
		Title:         title,
		Company:       company,
		Location:      location,
		JobURL:        url,
		Description:   description,
		// LinkedIn's current layout surfaces work mode (on-site/hybrid/
		// remote) rather than a seniority label, so we repurpose this field
		// for that — it's shown to the user as a plain badge either way.
		Seniority:      workMode,
		EmploymentType: employmentType,
		YOEMin:         yoeMin,
		YOEMax:         yoeMax,
		YOEExplicit:    explicit,
		EasyApply:      easyApply,
		PostedText:     postedText,
	}
	return job, nil
}

// splitPageTitle splits LinkedIn's "<job title> | <company> | LinkedIn"
// document title.
func splitPageTitle(pageTitle string) (title, company string) {
	parts := strings.Split(pageTitle, " | ")
	title = strings.TrimSpace(parts[0])
	if len(parts) >= 2 {
		company = strings.TrimSpace(parts[1])
	}
	return title, company
}

// companyFromAria turns `Company, Visa.` into `Visa`.
func companyFromAria(aria string) string {
	s := strings.TrimPrefix(aria, "Company,")
	s = strings.TrimSpace(s)
	s = strings.TrimSuffix(s, ".")
	return strings.TrimSpace(s)
}

// extractLocationAndPosted finds the metadata line LinkedIn renders just
// under the job title, shaped like "<location> · <posted> · <n> people
// clicked apply" (the trailing segments vary or are absent), and returns
// the location and, if present, the "posted" segment.
func extractLocationAndPosted(bodyText string) (location, posted string) {
	for _, line := range strings.Split(bodyText, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || !strings.Contains(line, " · ") {
			continue
		}
		if strings.HasPrefix(line, "Promoted") || strings.Contains(line, "notifications") {
			continue
		}
		segments := strings.Split(line, " · ")
		location = strings.TrimSpace(segments[0])
		if len(segments) >= 2 {
			posted = strings.TrimSpace(segments[1])
		}
		return location, posted
	}
	return "", ""
}

// firstMatchingLine returns the first standalone line in bodyText that
// exactly equals one of the candidate words (LinkedIn renders employment
// type / work mode each as their own short line near the top of the page).
func firstMatchingLine(bodyText string, candidates []string) string {
	for _, line := range strings.Split(bodyText, "\n") {
		line = strings.TrimSpace(line)
		for _, c := range candidates {
			if line == c {
				return c
			}
		}
	}
	return ""
}

// extractDescription pulls everything after the "About the job" marker
// LinkedIn renders above the actual posting body, trimmed at whichever
// trailing-section marker (if any) shows up first afterward.
func extractDescription(bodyText string) string {
	const marker = "About the job"
	idx := strings.Index(bodyText, marker)
	if idx == -1 {
		return ""
	}
	rest := bodyText[idx+len(marker):]

	cut := len(rest)
	for _, stop := range descriptionStopAt {
		if i := strings.Index(rest, stop); i != -1 && i < cut {
			cut = i
		}
	}
	rest = rest[:cut]

	// Hard cap as a last resort against any stop-marker we don't know about.
	const maxLen = 8000
	if len(rest) > maxLen {
		rest = rest[:maxLen]
	}
	return strings.TrimSpace(rest)
}
