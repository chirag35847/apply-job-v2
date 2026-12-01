package scraper

import (
	"regexp"
	"strconv"
)

var (
	// "3+ years", "5+ yrs"
	rePlus = regexp.MustCompile(`(?i)(\d{1,2})\s*\+\s*(?:years|yrs|yoe)`)
	// "3-5 years", "3 to 5 years"
	reRange = regexp.MustCompile(`(?i)(\d{1,2})\s*(?:-|to)\s*(\d{1,2})\s*(?:years|yrs|yoe)`)
	// "at least 3 years", "minimum of 4 years"
	reAtLeast = regexp.MustCompile(`(?i)(?:at least|minimum of|min\.?)\s*(\d{1,2})\s*(?:years|yrs|yoe)`)
	// plain "4 years of experience"
	rePlain = regexp.MustCompile(`(?i)(\d{1,2})\s*(?:years|yrs)\s*(?:of)?\s*experience`)
)

// ExtractYOE heuristically pulls a minimum/maximum years-of-experience range
// out of free-text job description copy, for postings that don't expose it
// as a structured field. Returns (nil, nil, false) if nothing matched.
func ExtractYOE(text string) (min *int, max *int, explicit bool) {
	if m := reRange.FindStringSubmatch(text); m != nil {
		lo, _ := strconv.Atoi(m[1])
		hi, _ := strconv.Atoi(m[2])
		return &lo, &hi, true
	}
	if m := rePlus.FindStringSubmatch(text); m != nil {
		lo, _ := strconv.Atoi(m[1])
		return &lo, nil, true
	}
	if m := reAtLeast.FindStringSubmatch(text); m != nil {
		lo, _ := strconv.Atoi(m[1])
		return &lo, nil, true
	}
	if m := rePlain.FindStringSubmatch(text); m != nil {
		lo, _ := strconv.Atoi(m[1])
		return &lo, nil, true
	}
	return nil, nil, false
}
