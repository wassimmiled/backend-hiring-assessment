package http

import (
	"errors"
	"net/http"
	"strings"

	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/domain"
)

// adInput is an ad as a client sent it, once checked.
type adInput struct {
	title      string
	priceCents int64
	photoURL   string
}

// checkAd turns the body of a creation, or one item of an import, into a valid ad.
func checkAd(item createAdBody) (adInput, error) {
	priceCents, err := resolveCents(item.PriceCents, item.Price)
	if err != nil {
		return adInput{}, badRequest("invalid_price", err.Error())
	}

	if err := validateAd(item.Title, item.PhotoURL, priceCents); err != nil {
		return adInput{}, badRequest("invalid_ad", err.Error())
	}

	return adInput{title: strings.TrimSpace(item.Title), priceCents: priceCents, photoURL: item.PhotoURL}, nil
}

// readBody decodes the JSON body of a request. A body that is too large or malformed is the client's mistake.
func readBody(rw http.ResponseWriter, r *http.Request, target any, limit int64) error {
	err := decodeBody(rw, r, target, limit)
	if err == nil {
		return nil
	}

	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		return &requestError{status: http.StatusRequestEntityTooLarge, code: "payload_too_large", detail: "the request body is too large"}
	}

	return badRequest("invalid_body", "the request body is not valid JSON or contains unknown fields")
}

// idempotencyKey returns the Idempotency-Key header, and false when it is longer than allowed.
func idempotencyKey(r *http.Request) (string, bool) {
	key := r.Header.Get(idempotencyKeyHeader)

	return key, len(key) <= maxIdempotencyKeyLength
}

// requireAdID reads the ad id of the path.
func requireAdID(r *http.Request) (domain.AdID, error) {
	id, err := adIDFromURL(r)
	if err != nil {
		return 0, badRequest("invalid_ad_id", "the ad id must be a number")
	}

	return id, nil
}
