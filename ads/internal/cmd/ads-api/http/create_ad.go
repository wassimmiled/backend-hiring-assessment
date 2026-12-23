package http

import (
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"strconv"
	"strings"

	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/usecase"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/common/middleware"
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
			rw.WriteHeader(http.StatusBadRequest)
			return
		}

		if err := validateAd(body.Title, body.PhotoURL, priceCents); err != nil {
			rw.WriteHeader(http.StatusBadRequest)
			return
		}

		adID, err := createAd(r.Context(), usecase.CreateAdRequest{
			Title:      strings.TrimSpace(body.Title),
			PriceCents: priceCents,
			PhotoURL:   body.PhotoURL,
			OwnerID:    middleware.UserIDFromRequest(r),
		})
		if err != nil {
			var quotaErr usecase.QuotaExceededError
			if errors.As(err, &quotaErr) {
				rw.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(quotaErr.RetryAfter.Seconds()))))
				rw.WriteHeader(http.StatusTooManyRequests)

				return
			}

			rw.WriteHeader(http.StatusInternalServerError)
			return
		}

		rw.Header().Set("Content-Type", "application/json")
		rw.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(rw).Encode(createAdResponse{ID: int64(adID)})
	}
}
