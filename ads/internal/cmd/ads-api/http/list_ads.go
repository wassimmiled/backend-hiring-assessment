package http

import (
	"net/http"
	"strconv"
	"time"

	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/domain"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/usecase"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/common/problem"
)

type listAdsItem struct {
	ID    int64  `json:"id"`
	Title string `json:"title"`
	// PriceCents is deprecated in favour of Price, and kept for clients that have not migrated yet.
	PriceCents int64     `json:"price_cents"`
	Price      float64   `json:"price"`
	PhotoURL   string    `json:"photo_url"`
	UserID     string    `json:"user_id"`
	CreatedAt  time.Time `json:"created_at"`
}

type listAdsResponse struct {
	Ads []listAdsItem `json:"ads"`
	// NextCursor is the value of the cursor parameter that returns the following page. It is absent on the last page.
	NextCursor string `json:"next_cursor,omitempty"`
}

func adToListAdsItem(a domain.Ad) listAdsItem {
	return listAdsItem{
		ID:         int64(a.ID),
		Title:      a.Title,
		PriceCents: a.Price,
		Price:      centsToPrice(a.Price),
		PhotoURL:   a.PhotoURL,
		UserID:     a.UserID.String(),
		CreatedAt:  a.CreatedAt.UTC(),
	}
}

func handlerListAds(listAds usecase.ListAdsFunc) http.HandlerFunc {
	return func(rw http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()

		req := usecase.ListAdsRequest{
			Title: q.Get("title"),
		}

		if raw := q.Get("user_id"); raw != "" {
			ownerID := domain.UserID(raw)
			req.OwnerID = ownerID
		}

		if raw := q.Get("limit"); raw != "" {
			limit, err := strconv.Atoi(raw)
			if err != nil || limit < 1 {
				problem.Write(rw, http.StatusBadRequest, "invalid_parameter", "limit must be an integer between 1 and 100")
				return
			}

			req.Limit = limit
		}

		req.Sort = domain.SortNewest
		if raw := q.Get("sort"); raw != "" {
			req.Sort = domain.SortOrder(raw)
			if !req.Sort.Valid() {
				problem.Write(rw, http.StatusBadRequest, "invalid_parameter", "sort must be one of newest, price_asc, price_desc")
				return
			}
		}

		if raw := q.Get("cursor"); raw != "" {
			after, err := decodeCursor(raw, req.Sort)
			if err != nil {
				problem.Write(rw, http.StatusBadRequest, "invalid_parameter", "cursor is not valid for this sort order")
				return
			}

			req.After = &after
		}

		minPrice, err := queryCents(q, "min_price_cents", "min_price")
		if err != nil {
			problem.Write(rw, http.StatusBadRequest, "invalid_parameter", "min_price / min_price_cents is not a valid, non-negative amount")
			return
		}

		maxPrice, err := queryCents(q, "max_price_cents", "max_price")
		if err != nil {
			problem.Write(rw, http.StatusBadRequest, "invalid_parameter", "max_price / max_price_cents is not a valid, non-negative amount")
			return
		}

		req.MinPriceCents = minPrice
		req.MaxPriceCents = maxPrice

		page, err := listAds(r.Context(), req)
		if err != nil {
			problem.Write(rw, http.StatusInternalServerError, "internal_error", "unexpected error")
			return
		}

		items := make([]listAdsItem, 0, len(page.Ads))
		for _, a := range page.Ads {
			items = append(items, adToListAdsItem(a))
		}

		resp := listAdsResponse{Ads: items}
		if page.Next != nil {
			resp.NextCursor = encodeCursor(*page.Next, req.Sort)
		}

		writeCacheableJSON(rw, r, resp)
	}
}
