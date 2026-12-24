package http

import (
	"net/http"

	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/usecase"
)

// updateAdBody is a partial update: the fields that are absent are left unchanged.
type updateAdBody struct {
	Title *string `json:"title"`
	// PriceCents is deprecated in favour of Price.
	PriceCents *int64   `json:"price_cents"`
	Price      *float64 `json:"price"`
	PhotoURL   *string  `json:"photo_url"`
}

// handlerUpdateAd serves PATCH /ads/{adID}.
func handlerUpdateAd(updateAd usecase.UpdateAdFunc) http.HandlerFunc {
	return func(rw http.ResponseWriter, r *http.Request) {
		req, err := parseUpdate(rw, r)
		if err != nil {
			writeError(rw, err)
			return
		}

		updated, err := updateAd(r.Context(), req)
		if err != nil {
			writeError(rw, err)
			return
		}

		rw.Header().Set("Content-Type", "application/json")
		_ = jsonEncode(rw, adToGetAdResponse(usecase.AdDetails{Ad: updated}))
	}
}
