package http

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/domain"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/common/problem"
)

func adIDFromURL(r *http.Request) (domain.AdID, error) {
	raw := r.PathValue("adID")

	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("ad id %q is not a number", raw)
	}

	return domain.AdID(id), nil
}

// maxBodyBytes bounds the size of a request body.
const maxBodyBytes = 1 << 20

func decodeBody(rw http.ResponseWriter, r *http.Request, target any, limit int64) error {
	decoder := json.NewDecoder(http.MaxBytesReader(rw, r.Body, limit))
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("unable to decode request body: %w", err)
	}

	return nil
}

// writeDecodeError answers 413 when the body was too large and 400 when it was malformed.
func writeDecodeError(rw http.ResponseWriter, err error) {
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		problem.Write(rw, http.StatusRequestEntityTooLarge, "payload_too_large", "the request body is too large")

		return
	}

	problem.Write(rw, http.StatusBadRequest, "invalid_body", "the request body is not valid JSON or contains unknown fields")
}

// errInvalidPrice is returned when a price cannot be turned into a non-negative amount of cents.
var errInvalidPrice = errors.New("invalid price")

// centsToPrice converts an amount in cents to the decimal price exposed by the API.
func centsToPrice(cents int64) float64 {
	return float64(cents) / 100
}

// priceToCents converts a decimal price to cents, rounding to the nearest cent so that 19.99 never becomes 1998.
func priceToCents(price float64) (int64, error) {
	if math.IsNaN(price) || math.IsInf(price, 0) || price < 0 || price > math.MaxInt64/100 {
		return 0, errInvalidPrice
	}

	return int64(math.Round(price * 100)), nil
}

// resolveCents returns the price in cents from the legacy price_cents field and the new price field. Both may be sent as long as they agree.
func resolveCents(priceCents int64, price *float64) (int64, error) {
	if price == nil {
		return priceCents, nil
	}

	cents, err := priceToCents(*price)
	if err != nil {
		return 0, err
	}

	if priceCents != 0 && priceCents != cents {
		return 0, fmt.Errorf("price and price_cents disagree: %w", errInvalidPrice)
	}

	return cents, nil
}

// queryCents reads a price bound given either in cents (centsKey) or as a decimal price (priceKey). It returns 0 when neither is set.
func queryCents(q url.Values, centsKey, priceKey string) (int64, error) {
	rawCents, rawPrice := q.Get(centsKey), q.Get(priceKey)

	switch {
	case rawCents != "" && rawPrice != "":
		return 0, fmt.Errorf("%s and %s are mutually exclusive: %w", centsKey, priceKey, errInvalidPrice)
	case rawCents != "":
		return strconv.ParseInt(rawCents, 10, 64)
	case rawPrice != "":
		price, err := strconv.ParseFloat(rawPrice, 64)
		if err != nil {
			return 0, err
		}

		return priceToCents(price)
	}

	return 0, nil
}

// cursorPayload is the content of the opaque pagination cursor. It remembers the sort order it was made for.
type cursorPayload struct {
	Sort      domain.SortOrder `json:"s"`
	CreatedAt time.Time        `json:"t"`
	Price     int64            `json:"p"`
	ID        int64            `json:"id"`
}

// encodeCursor turns a listing position into the opaque string handed to clients.
func encodeCursor(c domain.AdCursor, sort domain.SortOrder) string {
	raw, _ := json.Marshal(cursorPayload{Sort: sort, CreatedAt: c.CreatedAt.UTC(), Price: c.PriceCents, ID: int64(c.ID)})

	return base64.RawURLEncoding.EncodeToString(raw)
}

// decodeCursor is the inverse of encodeCursor. A cursor only makes sense for the order it was made for.
func decodeCursor(s string, sort domain.SortOrder) (domain.AdCursor, error) {
	raw, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return domain.AdCursor{}, fmt.Errorf("invalid cursor: %w", err)
	}

	var p cursorPayload
	if err := json.Unmarshal(raw, &p); err != nil || p.CreatedAt.IsZero() || p.ID <= 0 {
		return domain.AdCursor{}, errors.New("invalid cursor")
	}

	if p.Sort != sort {
		return domain.AdCursor{}, errors.New("cursor was made for another sort order")
	}

	return domain.AdCursor{CreatedAt: p.CreatedAt, PriceCents: p.Price, ID: domain.AdID(p.ID)}, nil
}
