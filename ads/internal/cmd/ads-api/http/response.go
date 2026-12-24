package http

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strings"

	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/common/problem"
)

// cacheControl lets shared caches and browsers reuse a read for a few seconds, which absorbs bursts on the hottest endpoints at the price of a short staleness.
const cacheControl = "public, max-age=5"

// writeCacheableJSON writes v as JSON with Cache-Control and an ETag, and answers 304 when the client already holds the same representation.
func writeCacheableJSON(rw http.ResponseWriter, r *http.Request, v any) {
	body, err := json.Marshal(v)
	if err != nil {
		problem.Write(rw, http.StatusInternalServerError, "internal_error", "unexpected error")

		return
	}

	sum := sha256.Sum256(body)
	etag := `"` + hex.EncodeToString(sum[:8]) + `"`

	rw.Header().Set("Cache-Control", cacheControl)
	rw.Header().Set("ETag", etag)

	if etagMatches(r.Header.Get("If-None-Match"), etag) {
		rw.WriteHeader(http.StatusNotModified)

		return
	}

	rw.Header().Set("Content-Type", "application/json")
	_, _ = rw.Write(append(body, '\n'))
}

func etagMatches(header, etag string) bool {
	for _, candidate := range strings.Split(header, ",") {
		candidate = strings.TrimPrefix(strings.TrimSpace(candidate), "W/")
		if candidate == etag || candidate == "*" {
			return true
		}
	}

	return false
}

func jsonEncode(rw http.ResponseWriter, v any) error {
	return json.NewEncoder(rw).Encode(v)
}
