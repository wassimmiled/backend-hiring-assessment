package domain

import (
	"strconv"
	"time"

	commonmodel "github.mpi-internal.com/leboncoin/backend-hiring-assessment/common/model"
)

// UserID is an alias for the shared user identifier type.
type UserID = commonmodel.UserID

// AdID uniquely identifies an Ad.
type AdID int64

// Ad is a classified ad published by a user.
type Ad struct {
	ID        AdID
	Title     string
	Price     int64
	PhotoURL  string
	UserID    UserID
	CreatedAt time.Time
}

// SortOrder is the order ads are listed in. Whatever the order, ties are broken by id so that the order is total and pagination never skips or repeats an ad.
type SortOrder string

const (
	// SortNewest lists the most recent ads first. It is the default.
	SortNewest SortOrder = "newest"
	// SortPriceAsc lists the cheapest ads first.
	SortPriceAsc SortOrder = "price_asc"
	// SortPriceDesc lists the most expensive ads first.
	SortPriceDesc SortOrder = "price_desc"
)

// Valid reports whether s is a known order.
func (s SortOrder) Valid() bool {
	return s == SortNewest || s == SortPriceAsc || s == SortPriceDesc
}

// AdCursor is the position of an ad in a listing. Listing "after" a cursor returns the ads that come next in the same order.
type AdCursor struct {
	CreatedAt  time.Time
	PriceCents int64
	ID         AdID
}

// String returns the decimal representation of the identifier.
func (id AdID) String() string { return strconv.FormatInt(int64(id), 10) }
