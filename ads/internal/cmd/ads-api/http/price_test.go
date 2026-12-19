package http

import (
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPriceToCents(t *testing.T) {
	for price, want := range map[float64]int64{0: 0, 19.99: 1999, 0.29: 29, 1.005: 100, 150: 15000} {
		got, err := priceToCents(price)
		require.NoError(t, err)
		assert.Equal(t, want, got, "price %v", price)
	}

	_, err := priceToCents(-1)
	assert.ErrorIs(t, err, errInvalidPrice)
}

func TestResolveCents(t *testing.T) {
	price := 19.99
	other := 5.0

	got, err := resolveCents(0, &price)
	require.NoError(t, err)
	assert.Equal(t, int64(1999), got)

	got, err = resolveCents(1999, &price)
	require.NoError(t, err)
	assert.Equal(t, int64(1999), got)

	got, err = resolveCents(1500, nil)
	require.NoError(t, err)
	assert.Equal(t, int64(1500), got)

	_, err = resolveCents(1999, &other)
	assert.ErrorIs(t, err, errInvalidPrice)
}

func TestQueryCents(t *testing.T) {
	got, err := queryCents(url.Values{"min_price": {"12.5"}}, "min_price_cents", "min_price")
	require.NoError(t, err)
	assert.Equal(t, int64(1250), got)

	got, err = queryCents(url.Values{"min_price_cents": {"300"}}, "min_price_cents", "min_price")
	require.NoError(t, err)
	assert.Equal(t, int64(300), got)

	_, err = queryCents(url.Values{"min_price": {"1"}, "min_price_cents": {"100"}}, "min_price_cents", "min_price")
	assert.Error(t, err)

	_, err = queryCents(url.Values{"min_price": {"abc"}}, "min_price_cents", "min_price")
	assert.Error(t, err)
}
