package usecase

import (
	"context"
	"fmt"

	adsdao "github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/domain"
)

const (
	// DefaultListLimit is the page size used when the caller does not ask for one.
	DefaultListLimit = 20
	// MaxListLimit is the largest page size a caller can get.
	MaxListLimit = 100
)

type (
	// ListAdsFunc returns one page of the ads matching the filters, newest first.
	ListAdsFunc func(ctx context.Context, req ListAdsRequest) (ListAdsResult, error)

	// ListAdsRequest describes which ads to return.
	ListAdsRequest struct {
		OwnerID       domain.UserID
		MinPriceCents int64
		MaxPriceCents int64
		Title         string
		// Limit is the page size. It defaults to DefaultListLimit and is capped to MaxListLimit.
		Limit int
		// Sort is the order of the listing. It defaults to domain.SortNewest.
		Sort domain.SortOrder
		// After is the Next cursor of the previous page. Nil requests the first page.
		After *domain.AdCursor
	}

	// ListAdsResult is one page of ads.
	ListAdsResult struct {
		Ads []domain.Ad
		// Next is the cursor to pass as After to get the following page. It is nil on the last page.
		Next *domain.AdCursor
	}

	listAds struct {
		adDAO adsdao.DAO
	}
)

// NewListAdsFunc returns a new ListAdsFunc.
func NewListAdsFunc(adDAO adsdao.DAO) ListAdsFunc {
	return listAds{adDAO: adDAO}.listAds
}

func (uc listAds) listAds(ctx context.Context, req ListAdsRequest) (ListAdsResult, error) {
	limit := req.Limit
	if limit <= 0 {
		limit = DefaultListLimit
	}

	limit = min(limit, MaxListLimit)

	sort := req.Sort
	if sort == "" {
		sort = domain.SortNewest
	}

	// Asking for one more ad than needed tells whether another page exists, without a count query.
	ads, err := uc.adDAO.SearchAds(ctx, adsdao.SearchAdsRequest{
		OwnerID:       req.OwnerID,
		MinPriceCents: req.MinPriceCents,
		MaxPriceCents: req.MaxPriceCents,
		Title:         req.Title,
		Limit:         limit + 1,
		Sort:          sort,
		After:         req.After,
	})
	if err != nil {
		return ListAdsResult{}, fmt.Errorf("unable to search ads: %w", err)
	}

	if len(ads) <= limit {
		return ListAdsResult{Ads: ads}, nil
	}

	ads = ads[:limit]
	last := ads[limit-1]

	return ListAdsResult{Ads: ads, Next: &domain.AdCursor{CreatedAt: last.CreatedAt, PriceCents: last.Price, ID: last.ID}}, nil
}
