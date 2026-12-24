package http

import (
	"net/http"
	"strings"

	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/usecase"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/common/middleware"
)

// parseUpdate reads and checks a partial update: only the fields that are present are validated and changed.
func parseUpdate(rw http.ResponseWriter, r *http.Request) (usecase.UpdateAdRequest, error) {
	adID, err := requireAdID(r)
	if err != nil {
		return usecase.UpdateAdRequest{}, err
	}

	var body updateAdBody
	if err := readBody(rw, r, &body, maxBodyBytes); err != nil {
		return usecase.UpdateAdRequest{}, err
	}

	req := usecase.UpdateAdRequest{ID: adID, OwnerID: middleware.UserIDFromRequest(r), PhotoURL: body.PhotoURL}

	if body.Title != nil {
		if err := validateTitle(*body.Title); err != nil {
			return req, badRequest("invalid_ad", err.Error())
		}

		title := strings.TrimSpace(*body.Title)
		req.Title = &title
	}

	if req.PriceCents, err = updatedPrice(body); err != nil {
		return req, err
	}

	if body.PhotoURL != nil {
		if err := validatePhotoURL(*body.PhotoURL); err != nil {
			return req, badRequest("invalid_ad", err.Error())
		}
	}

	if req.Title == nil && req.PriceCents == nil && req.PhotoURL == nil {
		return req, badRequest("empty_update", "send at least one of title, price, photo_url")
	}

	return req, nil
}

// updatedPrice returns the new price in cents, or nil when the update does not touch it.
func updatedPrice(body updateAdBody) (*int64, error) {
	if body.PriceCents == nil && body.Price == nil {
		return nil, nil //nolint:nilnil // nil means "unchanged", which is not an error
	}

	var cents int64
	if body.PriceCents != nil {
		cents = *body.PriceCents
	}

	cents, err := resolveCents(cents, body.Price)
	if err == nil {
		err = validatePrice(cents)
	}

	if err != nil {
		return nil, badRequest("invalid_price", err.Error())
	}

	return &cents, nil
}
