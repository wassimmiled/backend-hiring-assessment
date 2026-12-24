package http

import (
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"strings"

	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/usecase"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/common/middleware"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/common/problem"
)

type createAdBody struct {
	Title string `json:"title"`
	// PriceCents is deprecated in favour of Price, and kept for clients that have not migrated yet.
	PriceCents int64 `json:"price_cents"`
	// Price is the decimal price in euros, for example 19.99.
	Price    *float64 `json:"price,omitempty"`
	PhotoURL string   `json:"photo_url"`
}

type createAdResponse struct {
	ID int64 `json:"id"`
}

// handlerCreateAd serves POST /ads.
func handlerCreateAd(createAd usecase.CreateAdFunc) http.HandlerFunc {
	return func(rw http.ResponseWriter, r *http.Request) {
		var body createAdBody
		if err := decodeBody(rw, r, &body, maxBodyBytes); err != nil {
			writeDecodeError(rw, err)
			return
		}

		priceCents, err := resolveCents(body.PriceCents, body.Price)
		if err != nil {
			problem.Write(rw, http.StatusBadRequest, "invalid_price", err.Error())
			return
		}

		if err := validateAd(body.Title, body.PhotoURL, priceCents); err != nil {
			problem.Write(rw, http.StatusBadRequest, "invalid_ad", err.Error())
			return
		}

		key := r.Header.Get(idempotencyKeyHeader)
		if len(key) > maxIdempotencyKeyLength {
			problem.Write(rw, http.StatusBadRequest, "invalid_idempotency_key", "the Idempotency-Key must be at most 255 characters")
			return
		}

		adID, err := createAd(r.Context(), usecase.CreateAdRequest{
			IdempotencyKey: key,
			Title:          strings.TrimSpace(body.Title),
			PriceCents:     priceCents,
			PhotoURL:       body.PhotoURL,
			OwnerID:        middleware.UserIDFromRequest(r),
		})
		if err != nil {
			var quotaErr usecase.QuotaExceededError
			if errors.As(err, &quotaErr) {
				problem.WriteRetry(rw, http.StatusTooManyRequests, "quota_exceeded",
					"you can publish at most 5 ads per 24 hours", int(math.Ceil(quotaErr.RetryAfter.Seconds())))

				return
			}

			if errors.Is(err, usecase.ErrIdempotencyKeyReused) {
				problem.Write(rw, http.StatusUnprocessableEntity, "idempotency_key_reused", "this Idempotency-Key was already used with a different ad")
				return
			}

			problem.Write(rw, http.StatusInternalServerError, "internal_error", "unexpected error")
			return
		}

		rw.Header().Set("Content-Type", "application/json")
		rw.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(rw).Encode(createAdResponse{ID: int64(adID)})
	}
}
