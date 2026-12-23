package http

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestValidateAd(t *testing.T) {
	ok := "https://example.com/bike.jpg"

	for name, tt := range map[string]struct {
		title, url string
		cents      int64
		valid      bool
	}{
		"valid":              {"bike", ok, 1000, true},
		"free":               {"bike", ok, 0, true},
		"empty title":        {"", ok, 1000, false},
		"blank title":        {"   ", ok, 1000, false},
		"title too long":     {strings.Repeat("é", 101), ok, 1000, false},
		"title at the limit": {strings.Repeat("é", 100), ok, 1000, true},
		"negative price":     {"bike", ok, -1, false},
		"absurd price":       {"bike", ok, maxPriceCents + 1, false},
		"javascript url":     {"bike", "javascript:alert(1)", 1000, false},
		"file url":           {"bike", "file:///etc/passwd", 1000, false},
		"plain http url":     {"bike", "http://example.com/a.jpg", 1000, false},
		"relative url":       {"bike", "/a.jpg", 1000, false},
		"url without host":   {"bike", "https://", 1000, false},
		"empty url":          {"bike", "", 1000, false},
		"url too long":       {"bike", "https://example.com/" + strings.Repeat("a", 2048), 1000, false},
	} {
		t.Run(name, func(t *testing.T) {
			err := validateAd(tt.title, tt.url, tt.cents)
			if tt.valid {
				assert.NoError(t, err)
			} else {
				assert.ErrorIs(t, err, errInvalidAd)
			}
		})
	}
}

func TestETagMatches(t *testing.T) {
	assert.True(t, etagMatches(`"a"`, `"a"`))
	assert.True(t, etagMatches(`"b", "a"`, `"a"`))
	assert.True(t, etagMatches(`W/"a"`, `"a"`))
	assert.True(t, etagMatches(`*`, `"a"`))
	assert.False(t, etagMatches(`"b"`, `"a"`))
	assert.False(t, etagMatches(``, `"a"`))
}
