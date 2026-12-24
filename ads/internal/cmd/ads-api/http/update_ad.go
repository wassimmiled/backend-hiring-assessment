package http

import (
	"errors"
	"net/http"
	"strings"

	adsdao "github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/usecase"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/common/middleware"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/common/problem"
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
		adID, err := adIDFromURL(r)
		if err != nil {
			problem.Write(rw, http.StatusBadRequest, "invalid_ad_id", "the ad id must be a number")
			return
		}

		var body updateAdBody
		if err := decodeBody(rw, r, &body, maxBodyBytes); err != nil {
			writeDecodeError(rw, err)
			return
		}

		req := usecase.UpdateAdRequest{ID: adID, OwnerID: middleware.UserIDFromRequest(r), PhotoURL: body.PhotoURL}

		if body.Title != nil {
			if err := validateTitle(*body.Title); err != nil {
				problem.Write(rw, http.StatusBadRequest, "invalid_ad", err.Error())
				return
			}

			title := strings.TrimSpace(*body.Title)
			req.Title = &title
		}

		if body.PriceCents != nil || body.Price != nil {
			var cents int64
			if body.PriceCents != nil {
				cents = *body.PriceCents
			}

			cents, err = resolveCents(cents, body.Price)
			if err == nil {
				err = validatePrice(cents)
			}

			if err != nil {
				problem.Write(rw, http.StatusBadRequest, "invalid_price", err.Error())
				return
			}

			req.PriceCents = &cents
		}

		if body.PhotoURL != nil {
			if err := validatePhotoURL(*body.PhotoURL); err != nil {
				problem.Write(rw, http.StatusBadRequest, "invalid_ad", err.Error())
				return
			}
		}

		if req.Title == nil && req.PriceCents == nil && req.PhotoURL == nil {
			problem.Write(rw, http.StatusBadRequest, "empty_update", "send at least one of title, price, photo_url")
			return
		}

		updated, err := updateAd(r.Context(), req)
		if err != nil {
			if errors.Is(err, adsdao.ErrNotFound) {
				problem.Write(rw, http.StatusNotFound, "ad_not_found", "no such ad")
				return
			}

			problem.Write(rw, http.StatusInternalServerError, "internal_error", "unexpected error")

			return
		}

		rw.Header().Set("Content-Type", "application/json")
		_ = jsonEncode(rw, adToGetAdResponse(usecase.AdDetails{Ad: updated}))
	}
}
