package district

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

var (
	movieIDRe     = regexp.MustCompile(`-MV(\d+)`)
	movieCityRe   = regexp.MustCompile(`-in-([a-z0-9-]+)-MV(\d+)`)
	cinemaIDRe    = regexp.MustCompile(`-CD(\d+)`)
	cinemaCityRe  = regexp.MustCompile(`-in-([a-z0-9-]+)-CD(\d+)`)
	errSeatLayout = errors.New("District seat-layout URLs cannot be resolved directly; share the movie or theater page instead")
)

func ParseShareURL(rawURL string) (kind, contentID, cinemaID, citySlug, canonicalURL string, err error) {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" {
		return "", "", "", "", "", errors.New("empty District URL")
	}
	if !strings.Contains(trimmed, "://") {
		trimmed = "https://" + trimmed
	}

	u, err := url.Parse(trimmed)
	if err != nil {
		return "", "", "", "", "", fmt.Errorf("invalid District URL: %w", err)
	}
	if strings.Contains(strings.ToLower(u.Path), "/seat-layout/") {
		return "", "", "", "", "", errSeatLayout
	}

	cleanPath := strings.TrimRight(u.Path, "/")
	scheme := strings.ToLower(u.Scheme)
	if scheme == "" {
		scheme = "https"
	}
	canonicalURL = scheme + "://" + strings.ToLower(u.Host) + cleanPath

	if m := movieIDRe.FindStringSubmatch(cleanPath); len(m) == 2 {
		kind = "movie"
		contentID = m[1]
		if cm := movieCityRe.FindStringSubmatch(cleanPath); len(cm) >= 2 {
			citySlug = cm[1]
		}
		return kind, contentID, "", citySlug, canonicalURL, nil
	}

	if m := cinemaIDRe.FindStringSubmatch(cleanPath); len(m) == 2 {
		kind = "cinema"
		cinemaID = m[1]
		if cm := cinemaCityRe.FindStringSubmatch(cleanPath); len(cm) >= 2 {
			citySlug = cm[1]
		}
		return kind, "", cinemaID, citySlug, canonicalURL, nil
	}

	return "", "", "", "", "", fmt.Errorf("unrecognized District share URL: %s", rawURL)
}

// CanonicalMovieShareURL ensures a movie share URL includes -in-<citySlug> before -MV<id> when missing.
func CanonicalMovieShareURL(canonicalURL, fallbackCitySlug string) string {
	fallbackCitySlug = strings.TrimSpace(strings.ToLower(fallbackCitySlug))
	if fallbackCitySlug == "" || movieCityRe.MatchString(canonicalURL) {
		return canonicalURL
	}
	loc := movieIDRe.FindStringIndex(canonicalURL)
	if loc == nil {
		return canonicalURL
	}
	return canonicalURL[:loc[0]] + "-in-" + fallbackCitySlug + canonicalURL[loc[0]:]
}
