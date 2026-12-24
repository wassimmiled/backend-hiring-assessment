package http

import (
	"net/http"
	"strconv"

	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/domain"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/usecase"
)

func invalidParameter(detail string) error { return badRequest("invalid_parameter", detail) }

// parseListRequest reads the filters, the order, the page size and the cursor of GET /ads.
func parseListRequest(r *http.Request) (usecase.ListAdsRequest, error) {
	q := r.URL.Query()

	req := usecase.ListAdsRequest{Title: q.Get("title"), OwnerID: domain.UserID(q.Get("user_id")), Sort: domain.SortNewest}

	if raw := q.Get("limit"); raw != "" {
		limit, err := strconv.Atoi(raw)
		if err != nil || limit < 1 {
			return req, invalidParameter("limit must be an integer between 1 and 100")
		}

		req.Limit = limit
	}

	if raw := q.Get("sort"); raw != "" {
		req.Sort = domain.SortOrder(raw)
		if !req.Sort.Valid() {
			return req, invalidParameter("sort must be one of newest, price_asc, price_desc")
		}
	}

	// A cursor only makes sense for the order it was made for: it is read after the order.
	if raw := q.Get("cursor"); raw != "" {
		after, err := decodeCursor(raw, req.Sort)
		if err != nil {
			return req, invalidParameter("cursor is not valid for this sort order")
		}

		req.After = &after
	}

	var err error

	if req.MinPriceCents, err = queryCents(q, "min_price_cents", "min_price"); err != nil {
		return req, invalidParameter("min_price / min_price_cents is not a valid, non-negative amount")
	}

	if req.MaxPriceCents, err = queryCents(q, "max_price_cents", "max_price"); err != nil {
		return req, invalidParameter("max_price / max_price_cents is not a valid, non-negative amount")
	}

	return req, nil
}
