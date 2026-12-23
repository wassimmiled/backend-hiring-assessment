package http

import (
	"errors"
	"net/url"
	"strings"
	"unicode/utf8"
)

const (
	maxTitleRunes    = 100
	maxPhotoURLLen   = 2048
	maxPriceCents    = int64(10_000_000_000) // 100 million euros
	allowedURLScheme = "https"
)

var errInvalidAd = errors.New("invalid ad")

// validateAd checks the fields of an ad coming from a client. The photo URL is later rendered by web and mobile clients, hence it must be an absolute https URL: schemes such as javascript: or file: are refused.
func validateAd(title, photoURL string, priceCents int64) error {
	if trimmed := strings.TrimSpace(title); trimmed == "" || utf8.RuneCountInString(trimmed) > maxTitleRunes {
		return errInvalidAd
	}

	if priceCents < 0 || priceCents > maxPriceCents {
		return errInvalidAd
	}

	if len(photoURL) > maxPhotoURLLen {
		return errInvalidAd
	}

	u, err := url.Parse(photoURL)
	if err != nil || u.Scheme != allowedURLScheme || u.Host == "" {
		return errInvalidAd
	}

	return nil
}
