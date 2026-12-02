package scraper

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/chromedp/chromedp"
	"linkedin-tracker/backend/internal/models"
)

// Easy Apply's modal has no stable wrapper to scope queries to (no
// role="dialog", no aria-modal — see the investigation that led here), so
// instead of hunting for a container we tag every input/select/textarea
// that exists on the underlying job page *before* opening it, and from then
// on only ever look at untagged ones. The modal replaces its own content
// wholesale between pages (no stale fields survive a "Next" click), so this
// single baseline is enough for the whole flow, not just the first page.
const markExistingFieldsJS = `
Array.from(document.querySelectorAll('input, select, textarea')).forEach(el => {
	el.setAttribute('data-lt-seen', '1');
});
`

// scanFieldsJS finds every not-yet-seen, visible form field, tags each with
// a stable data-lt-id for later targeting, and returns a JSON description
// of it. Labels are resolved via <label for>, aria-label, aria-labelledby,
// or an ancestor <label> — accessibility hooks, not CSS classes, since
// LinkedIn's classes are hashed per build and carry no meaning.
const scanFieldsJS = `
(function(){
	function isVisible(el) {
		const r = el.getBoundingClientRect();
		return r.width > 0 && r.height > 0;
	}
	function labelFor(el) {
		if (el.id) {
			const l = document.querySelector('label[for="' + CSS.escape(el.id) + '"]');
			if (l && l.innerText.trim()) return l.innerText.trim();
		}
		const aria = el.getAttribute('aria-label');
		if (aria && aria.trim()) return aria.trim();
		const labelledby = el.getAttribute('aria-labelledby');
		if (labelledby) {
			const parts = labelledby.split(/\s+/).map(id => {
				const e = document.getElementById(id);
				return e ? e.innerText.trim() : '';
			}).filter(Boolean);
			if (parts.length) return parts.join(' ');
		}
		const asLabel = el.closest('label');
		if (asLabel && asLabel.innerText.trim()) return asLabel.innerText.trim();
		// Fallback for a question text that isn't programmatically
		// associated at all (no <label>, no aria-*) — just visually placed
		// near the field. Walk up a few ancestor levels and grab the first
		// sibling text found alongside the field, excluding the field's own
		// subtree.
		let container = el.parentElement;
		for (let hop = 0; hop < 4 && container; hop++) {
			const text = Array.from(container.childNodes)
				.filter(n => n !== el && !(n.nodeType === 1 && n.contains(el)))
				.map(n => (n.textContent || '').trim())
				.filter(Boolean)
				.join(' ')
				.trim();
			if (text && text.length > 1 && text.length < 200) return text;
			container = container.parentElement;
		}
		return '';
	}
	function groupLabel(el) {
		const fs = el.closest('fieldset');
		if (fs) {
			const legend = fs.querySelector('legend');
			if (legend && legend.innerText.trim()) return legend.innerText.trim();
			const aria = fs.getAttribute('aria-label');
			if (aria && aria.trim()) return aria.trim();
		}
		return labelFor(el);
	}

	const candidates = Array.from(document.querySelectorAll(
		'input:not([data-lt-seen]), select:not([data-lt-seen]), textarea:not([data-lt-seen])'
	)).filter(el => el.type === 'file' || isVisible(el));
	// File inputs are almost always visually hidden behind a styled "Upload"
	// button that proxies the click to them, so the normal visibility check
	// would skip them entirely — always include them regardless.

	const out = [];
	const handledRadioGroups = new Set();
	let n = 0;

	candidates.forEach(el => {
		if (el.type === 'radio') {
			// LinkedIn's generated "name" attribute isn't reliably unique per
			// question here (observed: two different Yes/No questions sharing
			// one name, which silently merged them — the second question's
			// "Yes" made the first read as already answered). The resolved
			// question label IS reliably distinct per question, so group by
			// that instead, scoped to this batch of not-yet-seen candidates.
			const gkey = groupLabel(el) || ('name:' + (el.name || '') + ':' + n);
			if (handledRadioGroups.has(gkey)) return;
			handledRadioGroups.add(gkey);
			const group = candidates.filter(c => c.type === 'radio' && (groupLabel(c) || ('name:' + (c.name || '') + ':' + n)) === gkey);
			const id = 'lt-f' + (n++);
			let hasValue = false;
			const options = group.map((g, i) => {
				g.setAttribute('data-lt-id', id + '-opt' + i);
				g.setAttribute('data-lt-seen', '1');
				if (g.checked) hasValue = true;
				return {value: g.value, label: labelFor(g) || g.value};
			});
			out.push({id: id, fieldType: 'radio', label: gkey, hasValue: hasValue, required: true, options: options});
			return;
		}
		const id = 'lt-f' + (n++);
		el.setAttribute('data-lt-id', id);
		el.setAttribute('data-lt-seen', '1');
		if (el.type === 'checkbox') {
			out.push({id: id, fieldType: 'checkbox', label: labelFor(el), hasValue: el.checked, required: !!el.required});
			return;
		}
		if (el.type === 'file') {
			// Resume/cover-letter upload. Never something to ask the user to
			// "type an answer" to — handled separately by the apply engine,
			// which uploads the tailored PDF here when one was approved.
			out.push({id: id, fieldType: 'file', label: labelFor(el), hasValue: el.value.trim() !== '', required: !!el.required});
			return;
		}
		const tag = el.tagName.toLowerCase();
		if (tag === 'select') {
			const options = Array.from(el.options).filter(o => o.value !== '').map(o => ({value: o.value, label: o.text.trim()}));
			out.push({id: id, fieldType: 'select', label: labelFor(el), hasValue: !!el.value, required: !!el.required, options: options});
			return;
		}
		const fieldType = tag === 'textarea' ? 'textarea' : (el.type === 'number' ? 'numeric' : 'text');
		out.push({id: id, fieldType: fieldType, label: labelFor(el), hasValue: el.value.trim() !== '', required: !!el.required});
	});

	return JSON.stringify(out);
})();
`

type scannedField struct {
	ID        string               `json:"id"`
	FieldType string               `json:"fieldType"`
	Label     string               `json:"label"`
	HasValue  bool                 `json:"hasValue"`
	Required  bool                 `json:"required"`
	Options   []models.ApplyOption `json:"options,omitempty"`
}

var keyNonAlnumRe = regexp.MustCompile(`[^a-z0-9]+`)

// NormalizeQuestionKey turns a question label into a stable lookup key,
// tolerant of punctuation/whitespace differences between postings that
// ask essentially the same question.
func NormalizeQuestionKey(label string) string {
	k := strings.ToLower(strings.TrimSpace(label))
	k = strings.Trim(k, "*: ")
	k = keyNonAlnumRe.ReplaceAllString(k, "-")
	return strings.Trim(k, "-")
}

// AnswerLookup resolves a saved answer for a normalized question key.
type AnswerLookup func(ctx context.Context, key string) (value string, found bool, err error)

// PendingField carries the internal DOM handle (dataLtID) for whichever
// field resolveCurrentPage most recently stopped on, so a later
// ContinueApply call can target that exact field without re-scanning (the
// page's other fields haven't changed, and re-scanning could in principle
// assign different ids if anything on the page shifted).
type PendingField struct {
	DataLtID  string
	FieldType string
	Options   []models.ApplyOption
}

// StartApply opens a job's Easy Apply modal and begins auto-filling it from
// saved answers, stopping at the first unanswered question or once the
// modal reaches its final review/submit step. If resumePath is non-empty,
// it's uploaded into any resume/file field the form has (a path on the
// browser container's filesystem — see the resume-files shared volume).
func (s *Scraper) StartApply(jobID, jobURL, resumePath string, lookup AnswerLookup) (*models.ApplyStatus, *PendingField, error) {
	runCtx, cancel := context.WithTimeout(s.ctx, 2*time.Minute)
	defer cancel()

	if err := chromedp.Run(runCtx, chromedp.Navigate(jobURL)); err != nil {
		return nil, nil, err
	}
	if err := waitForJobDetailReady(runCtx); err != nil {
		return nil, nil, err
	}

	var hasEasyApply bool
	if err := chromedp.Run(runCtx, chromedp.Evaluate(
		`!!document.querySelector('button[aria-label="Easy Apply to this job"]')`, &hasEasyApply,
	)); err != nil {
		return nil, nil, err
	}
	if !hasEasyApply {
		return &models.ApplyStatus{Status: "not_easy_apply", JobID: jobID,
			Message: "This job doesn't have a LinkedIn Easy Apply button (it applies on the company's own site)."}, nil, nil
	}

	if err := chromedp.Run(runCtx, chromedp.Evaluate(markExistingFieldsJS, nil)); err != nil {
		return nil, nil, err
	}
	if err := chromedp.Run(runCtx, chromedp.Click(`button[aria-label="Easy Apply to this job"]`, chromedp.ByQuery)); err != nil {
		return nil, nil, err
	}
	if err := chromedp.Run(runCtx, chromedp.Sleep(1500*time.Millisecond)); err != nil {
		return nil, nil, err
	}

	status, pending, err := s.resolveCurrentPage(runCtx, lookup, resumePath)
	if err != nil {
		return nil, nil, err
	}
	status.JobID = jobID
	return status, pending, nil
}

// ContinueApply fills in the one field the flow previously stopped on
// (identified by the PendingField StartApply/ContinueApply last returned),
// then keeps auto-filling from there the same way StartApply does, using
// the same open modal. resumePath should be passed through unchanged from
// the StartApply call that began this session, in case a resume/file field
// appears on a later page.
func (s *Scraper) ContinueApply(jobID string, field PendingField, value, resumePath string, lookup AnswerLookup) (*models.ApplyStatus, *PendingField, error) {
	runCtx, cancel := context.WithTimeout(s.ctx, 2*time.Minute)
	defer cancel()

	if err := fillField(runCtx, field.DataLtID, field.FieldType, field.Options, value); err != nil {
		return nil, nil, fmt.Errorf("fill answered field: %w", err)
	}

	status, pending, err := s.resolveCurrentPage(runCtx, lookup, resumePath)
	if err != nil {
		return nil, nil, err
	}
	status.JobID = jobID
	return status, pending, nil
}

// CancelApply closes the Easy Apply modal (via its "Dismiss" control) and
// discards the in-progress draft, without submitting anything.
func (s *Scraper) CancelApply(ctx context.Context) error {
	runCtx, cancel := context.WithTimeout(s.ctx, 30*time.Second)
	defer cancel()

	js := `(function(){
		const btn = Array.from(document.querySelectorAll('button')).find(b =>
			(b.getAttribute('aria-label')||'').toLowerCase() === 'dismiss');
		if (btn) { btn.click(); return true; }
		return false;
	})();`
	var clicked bool
	if err := chromedp.Run(runCtx, chromedp.Evaluate(js, &clicked)); err != nil {
		return err
	}
	if !clicked {
		return nil
	}
	// LinkedIn shows a "Save this application?" confirmation; discard it so
	// the next apply attempt starts from a clean slate.
	chromedp.Run(runCtx, chromedp.Sleep(800*time.Millisecond))
	discardJS := `(function(){
		const btn = Array.from(document.querySelectorAll('button')).find(b => /discard/i.test(b.textContent));
		if (btn) { btn.click(); return true; }
		return false;
	})();`
	var discarded bool
	chromedp.Run(runCtx, chromedp.Evaluate(discardJS, &discarded))
	return nil
}

// resolveCurrentPage scans whatever page of the modal is currently showing,
// auto-fills every field it has a saved answer for, and either: stops on
// the first field with no saved answer (needs_answer); advances to the next
// page and recurses once every field here is resolved; or reports
// ready_to_submit once the modal's final action button is "Review" or
// "Submit application" — which we deliberately never click ourselves.
func (s *Scraper) resolveCurrentPage(ctx context.Context, lookup AnswerLookup, resumePath string) (*models.ApplyStatus, *PendingField, error) {
	prevButtonLabel := ""
	noProgressStreak := 0

	for page := 1; page <= 25; page++ { // hard cap: never loop forever on an unexpected page
		var raw string
		if err := chromedp.Run(ctx, chromedp.Evaluate(scanFieldsJS, &raw)); err != nil {
			return nil, nil, err
		}
		var fields []scannedField
		if err := json.Unmarshal([]byte(raw), &fields); err != nil {
			return nil, nil, fmt.Errorf("parse scanned fields: %w", err)
		}

		for _, f := range fields {
			if f.FieldType == "file" {
				// Never something to ask the user to type an answer to. If a
				// tailored resume was approved for this application, attach
				// it here; otherwise leave LinkedIn's own default resume
				// selection alone.
				if resumePath != "" {
					if err := chromedp.Run(ctx, chromedp.SetUploadFiles(
						fmt.Sprintf(`[data-lt-id="%s"]`, f.ID), []string{resumePath}, chromedp.ByQuery,
					)); err != nil {
						return nil, nil, fmt.Errorf("attach resume: %w", err)
					}
					time.Sleep(600 * time.Millisecond) // let the upload UI settle
				}
				continue
			}
			if f.HasValue {
				continue
			}
			key := NormalizeQuestionKey(f.Label)
			label := f.Label
			if key == "" {
				// Label detection failed outright. This must NOT be treated
				// as "nothing to do" — that was a real bug: the field stays
				// empty, LinkedIn's own validation silently blocks the
				// advance, and the flow just spins until the stuck-detector
				// gives up. Surface it instead, even without a good label,
				// so the user can look at the browser panel and answer it;
				// the key is scoped to this field id so it's at least
				// resumable, even though it won't be reusable on another
				// application the way a real label's key is.
				label = "Unlabeled question — check the browser panel for context"
				key = "unlabeled-" + f.ID
			}
			value, found, err := lookup(ctx, key)
			if err != nil {
				return nil, nil, err
			}
			if !found {
				status := &models.ApplyStatus{
					Status: "needs_answer",
					Page:   page,
					Question: &models.ApplyQuestion{
						Key: key, Label: label, FieldType: f.FieldType, Options: f.Options,
					},
				}
				pending := &PendingField{DataLtID: f.ID, FieldType: f.FieldType, Options: f.Options}
				return status, pending, nil
			}
			if err := fillField(ctx, f.ID, f.FieldType, f.Options, value); err != nil {
				return nil, nil, fmt.Errorf("fill field %q: %w", f.Label, err)
			}
			// A small human-like gap between fields — filling an entire form
			// instantly, field after field with zero delay, is itself a
			// fairly obvious automation signal.
			time.Sleep(400 * time.Millisecond)
		}

		buttonLabel, err := clickAdvanceButton(ctx)
		if err != nil {
			return nil, nil, err
		}

		// If this pass filled nothing new and we just clicked the exact same
		// advance button (by label) as last time, the page almost certainly
		// didn't move — the form's own validation is silently rejecting that
		// click (observed on a Workable-hosted form whose fields didn't
		// accept our fill). Clicking it again won't do anything different,
		// so stop instead of burning through the full retry cap.
		if len(fields) == 0 && buttonLabel != "" && buttonLabel == prevButtonLabel {
			noProgressStreak++
		} else {
			noProgressStreak = 0
		}
		prevButtonLabel = buttonLabel
		if noProgressStreak >= 2 {
			return &models.ApplyStatus{Status: "error", Page: page,
				Message: "The form stopped advancing — it may be rejecting an answer in a way this tool can't detect. Check the browser panel directly."}, nil, nil
		}

		switch buttonLabel {
		case "":
			return &models.ApplyStatus{Status: "error", Message: "Couldn't find Next/Review/Submit button on the Easy Apply form."}, nil, nil
		case "submit":
			return &models.ApplyStatus{Status: "ready_to_submit", Page: page,
				Message: "All questions answered. Review it in the browser panel and click Submit yourself."}, nil, nil
		default: // "next" or "review" — advanced to another page, loop and scan it
			if err := chromedp.Run(ctx, chromedp.Sleep(1200*time.Millisecond)); err != nil {
				return nil, nil, err
			}
		}
	}
	return &models.ApplyStatus{Status: "error", Message: "Easy Apply form had more pages than expected; stopped to avoid looping forever."}, nil, nil
}

// clickAdvanceButton looks for the modal's primary action button and clicks
// it UNLESS it's the final "Submit application" — in which case we report
// "submit" without touching it, since submitting a real application is not
// something to do without the user's own deliberate click.
func clickAdvanceButton(ctx context.Context) (string, error) {
	js := `(function(){
		const btns = Array.from(document.querySelectorAll('button'));
		const find = (re) => btns.find(b => re.test(b.textContent.trim()) && b.offsetParent !== null);
		const submit = find(/^submit application$/i);
		if (submit) return 'submit';
		const review = find(/^review$/i);
		if (review) { review.click(); return 'review'; }
		const next = find(/^next$/i);
		if (next) { next.click(); return 'next'; }
		return '';
	})();`
	var result string
	if err := chromedp.Run(ctx, chromedp.Evaluate(js, &result)); err != nil {
		return "", err
	}
	return result, nil
}

// fillField writes value into the field tagged dataLtID, using whichever
// mechanism that field type needs. Text/select/textarea go through the
// native property setter so React's own change detection picks it up
// (plain `el.value = x` is invisible to a React-controlled input); radio
// and checkbox use a real synthetic click instead, which is the only
// reliable way to flip those for a listener bound via onClick/onChange.
func fillField(ctx context.Context, dataLtID, fieldType string, options []models.ApplyOption, value string) error {
	switch fieldType {
	case "radio":
		optIdx := matchOptionIndex(options, value)
		if optIdx < 0 {
			return fmt.Errorf("no option on this form matches saved answer %q", value)
		}
		sel := fmt.Sprintf(`[data-lt-id="%s-opt%d"]`, dataLtID, optIdx)
		return chromedp.Run(ctx, chromedp.Click(sel, chromedp.ByQuery))

	case "checkbox":
		wantChecked := isAffirmative(value)
		js := fmt.Sprintf(`(function(){
			const el = document.querySelector('[data-lt-id=%q]');
			if (!el) return 'missing';
			if (el.checked !== %t) el.click();
			return 'ok';
		})();`, dataLtID, wantChecked)
		var res string
		return chromedp.Run(ctx, chromedp.Evaluate(js, &res))

	case "select":
		optIdx := matchOptionIndex(options, value)
		if optIdx < 0 {
			return fmt.Errorf("no option on this form matches saved answer %q", value)
		}
		js := fmt.Sprintf(`(function(){
			const el = document.querySelector('[data-lt-id=%q]');
			if (!el) return 'missing';
			const setter = Object.getOwnPropertyDescriptor(window.HTMLSelectElement.prototype, 'value').set;
			setter.call(el, %q);
			el.dispatchEvent(new Event('input', {bubbles: true}));
			el.dispatchEvent(new Event('change', {bubbles: true}));
			return 'ok';
		})();`, dataLtID, options[optIdx].Value)
		var res string
		return chromedp.Run(ctx, chromedp.Evaluate(js, &res))

	default: // text, numeric, textarea
		// Some embedded application forms (observed: a Workable-hosted one)
		// don't pick up a value set via the native property setter + a
		// synthetic input/change event — whatever reactivity they use isn't
		// listening for that. Real simulated keystrokes work universally
		// (indistinguishable from genuine typing at the browser level), so
		// click the field, clear anything already in it, and type.
		sel := fmt.Sprintf(`[data-lt-id="%s"]`, dataLtID)
		if err := chromedp.Run(ctx, chromedp.Click(sel, chromedp.ByQuery)); err != nil {
			return err
		}
		if err := chromedp.Run(ctx, chromedp.Clear(sel, chromedp.ByQuery)); err != nil {
			return err
		}
		return chromedp.Run(ctx, chromedp.SendKeys(sel, value, chromedp.ByQuery))
	}
}

// matchOptionIndex finds the option whose label best matches a saved
// answer value (case-insensitive exact match first, then substring).
func matchOptionIndex(options []models.ApplyOption, value string) int {
	v := strings.ToLower(strings.TrimSpace(value))
	for i, o := range options {
		if strings.ToLower(strings.TrimSpace(o.Label)) == v {
			return i
		}
	}
	for i, o := range options {
		if strings.Contains(strings.ToLower(o.Label), v) {
			return i
		}
	}
	return -1
}

func isAffirmative(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "yes", "true", "y", "1", "checked":
		return true
	default:
		return false
	}
}
