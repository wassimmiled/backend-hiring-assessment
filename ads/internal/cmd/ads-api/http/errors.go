package http

import (
	"errors"
	"math"
	"net/http"

	adsdao "github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/usecase"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/common/problem"
)

// requestError is a mistake of the client that a handler found while reading the request, with the problem to report it.
type requestError struct {
	status int
	code   string
	detail string
}

func (e *requestError) Error() string { return e.code + ": " + e.detail }

func badRequest(code, detail string) error {
	return &requestError{status: http.StatusBadRequest, code: code, detail: detail}
}

// writeError answers a failed request with the right problem: the mistake the handler found in the request, a known
// failure of a use case, or, for anything else, an unexpected error whose cause is never sent to the client.
func writeError(rw http.ResponseWriter, err error) {
	var (
		invalid *requestError
		quota   usecase.QuotaExceededError
	)

	switch {
	case errors.As(err, &invalid):
		problem.Write(rw, invalid.status, invalid.code, invalid.detail)
	case errors.As(err, &quota):
		problem.WriteRetry(rw, http.StatusTooManyRequests, "quota_exceeded",
			"you can publish at most 5 ads per 24 hours", int(math.Ceil(quota.RetryAfter.Seconds())))
	case errors.Is(err, usecase.ErrIdempotencyKeyReused):
		problem.Write(rw, http.StatusUnprocessableEntity, "idempotency_key_reused", "this Idempotency-Key was already used with a different payload")
	case errors.Is(err, adsdao.ErrUnknownOwner):
		problem.Write(rw, http.StatusUnprocessableEntity, "unknown_owner", "the owner does not exist")
	case errors.Is(err, adsdao.ErrNotFound):
		problem.Write(rw, http.StatusNotFound, "ad_not_found", "no such ad")
	default:
		problem.Write(rw, http.StatusInternalServerError, "internal_error", "unexpected error")
	}
}
