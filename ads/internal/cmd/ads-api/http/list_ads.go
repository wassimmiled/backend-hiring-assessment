package http

import (
	"net/http"
	"time"

	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/domain"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/usecase"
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
		req, err := parseListRequest(r)
		if err != nil {
			writeError(rw, err)
			return
		}

		page, err := listAds(r.Context(), req)
		if err != nil {
			writeError(rw, err)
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
