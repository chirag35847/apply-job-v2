package models

import "time"

// Job is a single LinkedIn job posting as stored in Postgres.
type Job struct {
	ID             int64     `json:"id"`
	LinkedInJobID  string    `json:"linkedinJobId"`
	Title          string    `json:"title"`
	Company        string    `json:"company"`
	Location       string    `json:"location"`
	JobURL         string    `json:"jobUrl"`
	Description    string    `json:"description"`
	EmploymentType string    `json:"employmentType"`
	Seniority      string    `json:"seniority"`
	SalaryText     string    `json:"salaryText"`
	YOEMin         *int      `json:"yoeMin"`
	YOEMax         *int      `json:"yoeMax"`
	YOEExplicit    bool      `json:"yoeExplicit"`
	EasyApply      bool      `json:"easyApply"`
	PostedText     string    `json:"postedText"`
	ScrapedAt      time.Time `json:"scrapedAt"`
	IsFavorite     bool      `json:"isFavoriteCompany"`
}

// FavoriteCompany is a company the user has starred.
type FavoriteCompany struct {
	ID        int64     `json:"id"`
	Company   string    `json:"company"`
	CreatedAt time.Time `json:"createdAt"`
}

// JobFilter captures the query params the frontend can filter jobs by.
type JobFilter struct {
	Company       string
	Keyword       string
	Location      string
	MinYOE        *int
	MaxYOE        *int
	FavoritesOnly bool
}

// LoginStatus is returned by GET /api/login/status.
type LoginStatus struct {
	LoggedIn   bool       `json:"loggedIn"`
	LoggedInAt *time.Time `json:"loggedInAt,omitempty"`
}

// SavedAnswer is a reusable answer to one Easy Apply screening question,
// keyed by a normalized form of the question's label so it can be matched
// again on a future application that asks the same (or near-identical)
// question.
type SavedAnswer struct {
	ID            int64     `json:"id"`
	QuestionKey   string    `json:"questionKey"`
	QuestionLabel string    `json:"questionLabel"`
	FieldType     string    `json:"fieldType"`
	AnswerValue   string    `json:"answerValue"`
	CreatedAt     time.Time `json:"createdAt"`
	UpdatedAt     time.Time `json:"updatedAt"`
}

// ApplyOption is one choice in a select/radio question.
type ApplyOption struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

// ApplyQuestion describes one still-unanswered field the apply engine
// stopped on, for the frontend to render and answer.
type ApplyQuestion struct {
	Key       string        `json:"key"`
	Label     string        `json:"label"`
	FieldType string        `json:"fieldType"` // text | numeric | select | radio | checkbox | textarea
	Options   []ApplyOption `json:"options,omitempty"`
}

// ApplyStatus is returned by every /api/apply/* endpoint to describe where
// the in-progress application currently stands.
type ApplyStatus struct {
	Status     string         `json:"status"` // needs_answer | ready_to_submit | not_easy_apply | error
	JobID      string         `json:"jobId,omitempty"`
	Question   *ApplyQuestion `json:"question,omitempty"`
	Message    string         `json:"message,omitempty"`
	Page       int            `json:"page,omitempty"`
	TotalPages int            `json:"totalPages,omitempty"`
}
