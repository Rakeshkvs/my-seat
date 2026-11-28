package bms

import (
	"fmt"
	"net/url"
	"strings"
)

func ParseShareURL(rawURL string) (kind, eventCode, venueCode, sessionID, dateCode, citySlug string, err error) {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return "", "", "", "", "", "", fmt.Errorf("invalid url: %w", err)
	}

	host := strings.ToLower(strings.TrimPrefix(u.Hostname(), "www."))
	trimmedPath := strings.Trim(u.Path, "/")
	if host == "bookmy.show" {
		if trimmedPath == "" {
			return "", "", "", "", "", "", fmt.Errorf("empty bookmy.show shortlink path")
		}
		return "shortlink", "", "", "", "", "", nil
	}

	if host != "in.bookmyshow.com" && host != "bookmyshow.com" {
		return "", "", "", "", "", "", fmt.Errorf("unsupported bookmyshow host %q", u.Hostname())
	}

	if trimmedPath == "" {
		return "", "", "", "", "", "", fmt.Errorf("empty bookmyshow path")
	}
	parts := strings.Split(trimmedPath, "/")

	// /seat-layout/{eventCode}/{venueCode}/{sessionId}/{dateCode}
	if parts[0] == "seat-layout" && len(parts) >= 5 {
		return "show", parts[1], parts[2], parts[3], parts[4], "", nil
	}

	// /movies/{city}/{slug}/buytickets/{eventCode}[/{dateCode}]
	if parts[0] == "movies" && len(parts) >= 5 && parts[3] == "buytickets" {
		dc := ""
		if len(parts) >= 6 {
			dc = parts[5]
		}
		return "movie", parts[4], "", "", dc, parts[1], nil
	}

	// /{city}/movies/{slug}/{eventCode}
	if len(parts) >= 4 && parts[1] == "movies" {
		return "movie", parts[3], "", "", "", parts[0], nil
	}

	// /buytickets/{venueSlug}/cinema-{city}-{venueCode}-MT[/{dateCode}]
	if parts[0] == "buytickets" && len(parts) >= 3 && strings.HasPrefix(parts[2], "cinema-") {
		seg := strings.TrimPrefix(parts[2], "cinema-")
		seg = strings.TrimSuffix(seg, "-MT")
		lastDash := strings.LastIndexByte(seg, '-')
		if lastDash <= 0 || lastDash >= len(seg)-1 {
			return "", "", "", "", "", "", fmt.Errorf("malformed cinema segment %q", parts[2])
		}
		dc := ""
		if len(parts) >= 4 {
			dc = parts[3]
		}
		return "cinema", "", seg[lastDash+1:], "", dc, seg[:lastDash], nil
	}

	return "", "", "", "", "", "", fmt.Errorf("unrecognized bookmyshow url path %q", u.Path)
}
