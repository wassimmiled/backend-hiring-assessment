package http

import (
	"encoding/json"
	"net/http"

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
		if err := readBody(rw, r, &body, maxBodyBytes); err != nil {
			writeError(rw, err)
			return
		}

		ad, err := checkAd(body)
		if err != nil {
			writeError(rw, err)
			return
		}

		key, ok := idempotencyKey(r)
		if !ok {
			problem.Write(rw, http.StatusBadRequest, "invalid_idempotency_key", "the Idempotency-Key must be at most 255 characters")
			return
		}

		adID, err := createAd(r.Context(), usecase.CreateAdRequest{
			IdempotencyKey: key,
			Title:          ad.title,
			PriceCents:     ad.priceCents,
			PhotoURL:       ad.photoURL,
			OwnerID:        middleware.UserIDFromRequest(r),
		})
		if err != nil {
			writeError(rw, err)
			return
		}

		rw.Header().Set("Content-Type", "application/json")
		rw.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(rw).Encode(createAdResponse{ID: int64(adID)})
	}
}
