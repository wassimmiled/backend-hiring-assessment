package http

import (
	"errors"
	"fmt"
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
	if err := validateTitle(title); err != nil {
		return err
	}

	if err := validatePrice(priceCents); err != nil {
		return err
	}

	return validatePhotoURL(photoURL)
}

func validateTitle(title string) error {
	if trimmed := strings.TrimSpace(title); trimmed == "" || utf8.RuneCountInString(trimmed) > maxTitleRunes {
		return fmt.Errorf("%w: title must be 1 to %d characters", errInvalidAd, maxTitleRunes)
	}

	return nil
}

func validatePrice(priceCents int64) error {
	if priceCents < 0 || priceCents > maxPriceCents {
		return fmt.Errorf("%w: price must be between 0 and %d", errInvalidAd, maxPriceCents/100)
	}

	return nil
}

func validatePhotoURL(photoURL string) error {
	u, err := url.Parse(photoURL)
	if len(photoURL) > maxPhotoURLLen || err != nil || u.Scheme != allowedURLScheme || u.Host == "" {
		return fmt.Errorf("%w: photo_url must be an absolute https URL of at most %d characters", errInvalidAd, maxPhotoURLLen)
	}

	return nil
}
