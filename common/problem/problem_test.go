package problem

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWrite(t *testing.T) {
	rec := httptest.NewRecorder()

	Write(rec, http.StatusNotFound, "", "")

	assert.Equal(t, http.StatusNotFound, rec.Code)
	assert.Equal(t, ContentType, rec.Header().Get("Content-Type"))

	var got Problem
	require.NoError(t, json.NewDecoder(rec.Body).Decode(&got))
	assert.Equal(t, Problem{Type: "about:blank", Title: "Not Found", Status: 404, Code: "not_found"}, got)
}

func TestWriteRetry(t *testing.T) {
	rec := httptest.NewRecorder()

	WriteRetry(rec, http.StatusTooManyRequests, "quota_exceeded", "too many ads", 90)

	assert.Equal(t, "90", rec.Header().Get("Retry-After"))

	var got Problem
	require.NoError(t, json.NewDecoder(rec.Body).Decode(&got))
	assert.Equal(t, "quota_exceeded", got.Code)
	assert.Equal(t, "too many ads", got.Detail)
	assert.Equal(t, 90, got.RetryAfterSeconds)
}
