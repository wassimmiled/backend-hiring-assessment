package http

import (
	"errors"
	"net/http"
	"time"

	adsdao "github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/usecase"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/common/problem"
)

type getAdResponse struct {
	ID    int64  `json:"id"`
	Title string `json:"title"`
	// PriceCents is deprecated in favour of Price, and kept for clients that have not migrated yet.
	PriceCents int64     `json:"price_cents"`
	Price      float64   `json:"price"`
	PhotoURL   string    `json:"photo_url"`
	UserID     string    `json:"user_id"`
	Username   string    `json:"username,omitempty"`
	CreatedAt  time.Time `json:"created_at"`
}

func adToGetAdResponse(d usecase.AdDetails) getAdResponse {
	a := d.Ad

	return getAdResponse{
		ID:         int64(a.ID),
		Title:      a.Title,
		PriceCents: a.Price,
		Price:      centsToPrice(a.Price),
		PhotoURL:   a.PhotoURL,
		UserID:     a.UserID.String(),
		Username:   d.Username,
		CreatedAt:  a.CreatedAt.UTC(),
	}
}

func handlerGetAd(getAd usecase.GetAdByIDFunc) http.HandlerFunc {
	return func(rw http.ResponseWriter, r *http.Request) {
		adID, err := adIDFromURL(r)
		if err != nil {
			problem.Write(rw, http.StatusBadRequest, "invalid_ad_id", "the ad id must be a number")

			return
		}

		ad, err := getAd(r.Context(), adID)
		if err != nil {
			if errors.Is(err, adsdao.ErrNotFound) {
				problem.Write(rw, http.StatusNotFound, "ad_not_found", "no such ad")
			} else {
				problem.Write(rw, http.StatusInternalServerError, "internal_error", "unexpected error")
			}

			return
		}

		writeCacheableJSON(rw, r, adToGetAdResponse(ad))
	}
}
