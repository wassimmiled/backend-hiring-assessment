// Package problem writes errors as RFC 9457 "problem details" documents (application/problem+json), so that every error of the API has the same machine-readable shape: web and mobile clients can switch on `code` and show `detail`.
package problem

import (
	"encoding/json"
	"net/http"
	"strings"
)

// ContentType is the media type of a problem document.
const ContentType = "application/problem+json"

// Problem is a problem details document.
type Problem struct {
	// Type identifies the kind of problem. "about:blank" means there is nothing more to say than the HTTP status.
	Type string `json:"type"`
	// Title is the HTTP reason phrase.
	Title string `json:"title"`
	// Status is the HTTP status code.
	Status int `json:"status"`
	// Code is a stable identifier clients can switch on, for example "quota_exceeded".
	Code string `json:"code"`
	// Detail explains this occurrence in a sentence meant for a developer. It never contains internal information.
	Detail string `json:"detail,omitempty"`
	// RetryAfterSeconds tells when to retry, for rate limits and quotas.
	RetryAfterSeconds int `json:"retry_after_seconds,omitempty"`
}

// Write sends a problem. An empty code defaults to the snake-cased status text ("not_found"), an empty detail is omitted.
func Write(rw http.ResponseWriter, status int, code, detail string) {
	WriteRetry(rw, status, code, detail, 0)
}

// WriteRetry is Write for a problem that clears up after retryAfterSeconds: it also sets the Retry-After header.
func WriteRetry(rw http.ResponseWriter, status int, code, detail string, retryAfterSeconds int) {
	title := http.StatusText(status)
	if code == "" {
		code = strings.ToLower(strings.ReplaceAll(title, " ", "_"))
	}

	if retryAfterSeconds > 0 {
		rw.Header().Set("Retry-After", itoa(retryAfterSeconds))
	}

	rw.Header().Set("Content-Type", ContentType)
	rw.WriteHeader(status)

	_ = json.NewEncoder(rw).Encode(Problem{
		Type:              "about:blank",
		Title:             title,
		Status:            status,
		Code:              code,
		Detail:            detail,
		RetryAfterSeconds: retryAfterSeconds,
	})
}

func itoa(n int) string {
	b, _ := json.Marshal(n)

	return string(b)
}
