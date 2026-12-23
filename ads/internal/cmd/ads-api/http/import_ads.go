package http

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	adsdao "github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/usecase"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/common/middleware"
)

const (
	// idempotencyKeyHeader lets a client safely retry an import: the same key never creates the ads twice.
	idempotencyKeyHeader = "Idempotency-Key"
	// maxImportAds bounds the size of a single import.
	maxImportAds = 1000
	// maxIdempotencyKeyLength bounds the size of the key stored with each import.
	maxIdempotencyKeyLength = 255
	// maxImportBodyBytes bounds the size of an import request.
	maxImportBodyBytes = 4 << 20
)

type importAdsBody struct {
	Ads []createAdBody `json:"ads"`
}

type importAdsResponse struct {
	IDs []int64 `json:"ids"`
}

// handlerImportAds serves POST /ads/import. The import is all or nothing.
func handlerImportAds(importAds usecase.ImportAdsFunc) http.HandlerFunc {
	return func(rw http.ResponseWriter, r *http.Request) {
		var body importAdsBody
		if err := decodeBody(rw, r, &body, maxImportBodyBytes); err != nil {
			writeDecodeError(rw, err)
			return
		}

		key := r.Header.Get(idempotencyKeyHeader)
		if len(body.Ads) > maxImportAds || len(key) > maxIdempotencyKeyLength {
			rw.WriteHeader(http.StatusBadRequest)
			return
		}

		items := make([]usecase.ImportAd, 0, len(body.Ads))
		for _, item := range body.Ads {
			priceCents, err := resolveCents(item.PriceCents, item.Price)
			if err != nil {
				rw.WriteHeader(http.StatusBadRequest)
				return
			}

			if err := validateAd(item.Title, item.PhotoURL, priceCents); err != nil {
				rw.WriteHeader(http.StatusBadRequest)
				return
			}

			items = append(items, usecase.ImportAd{Title: strings.TrimSpace(item.Title), PriceCents: priceCents, PhotoURL: item.PhotoURL})
		}

		ids := []int64{}

		if len(items) > 0 {
			adIDs, err := importAds(r.Context(), usecase.ImportAdsRequest{
				OwnerID:        middleware.UserIDFromRequest(r),
				IdempotencyKey: key,
				Ads:            items,
			})
			if err != nil {
				switch {
				case errors.Is(err, usecase.ErrIdempotencyKeyReused), errors.Is(err, adsdao.ErrUnknownOwner):
					rw.WriteHeader(http.StatusUnprocessableEntity)
				default:
					rw.WriteHeader(http.StatusInternalServerError)
				}

				return
			}

			for _, id := range adIDs {
				ids = append(ids, int64(id))
			}
		}

		rw.Header().Set("Content-Type", "application/json")
		rw.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(rw).Encode(importAdsResponse{IDs: ids})
	}
}
