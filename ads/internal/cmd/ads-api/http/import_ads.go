package http

import (
	"encoding/json"
	"net/http"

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

// parseImport reads and checks a bulk import: every ad is validated like a manual creation, and nothing is imported if one is not.
func parseImport(rw http.ResponseWriter, r *http.Request) (usecase.ImportAdsRequest, error) {
	var body importAdsBody
	if err := readBody(rw, r, &body, maxImportBodyBytes); err != nil {
		return usecase.ImportAdsRequest{}, err
	}

	key, ok := idempotencyKey(r)
	if len(body.Ads) > maxImportAds || !ok {
		return usecase.ImportAdsRequest{}, badRequest("invalid_import", "at most 1000 ads and an Idempotency-Key of at most 255 characters")
	}

	items := make([]usecase.ImportAd, 0, len(body.Ads))

	for _, item := range body.Ads {
		ad, err := checkAd(item)
		if err != nil {
			return usecase.ImportAdsRequest{}, err
		}

		items = append(items, usecase.ImportAd{Title: ad.title, PriceCents: ad.priceCents, PhotoURL: ad.photoURL})
	}

	return usecase.ImportAdsRequest{OwnerID: middleware.UserIDFromRequest(r), IdempotencyKey: key, Ads: items}, nil
}

// handlerImportAds serves POST /ads/import. The import is all or nothing.
func handlerImportAds(importAds usecase.ImportAdsFunc) http.HandlerFunc {
	return func(rw http.ResponseWriter, r *http.Request) {
		req, err := parseImport(rw, r)
		if err != nil {
			writeError(rw, err)
			return
		}

		ids := []int64{}

		if len(req.Ads) > 0 {
			adIDs, err := importAds(r.Context(), req)
			if err != nil {
				writeError(rw, err)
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
