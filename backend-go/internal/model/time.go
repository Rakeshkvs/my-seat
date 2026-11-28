package model

import (
	"fmt"
	"strings"
	"time"
)

// India uses UTC+05:30 year-round with no DST, so a fixed zone avoids OS tzdata dependencies.
var istLoc = time.FixedZone("IST", 5*3600+30*60)

func ISTLocation() *time.Location {
	return istLoc
}

func FormatShowTimeIST(ms int64) string {
	if ms <= 0 {
		return ""
	}
	return time.UnixMilli(ms).In(istLoc).Format("02 Jan, 03:04 PM")
}

func FormatClockIST(ms int64) string {
	if ms <= 0 {
		return ""
	}
	return time.UnixMilli(ms).In(istLoc).Format("03:04 PM")
}

func MakeShowID(provider, venueCode, sessionID string) string {
	return fmt.Sprintf("%s:%s:%s", provider, venueCode, sessionID)
}

func MakeMovieGroupKey(movieTitle, city string) string {
	return strings.ToLower(strings.TrimSpace(movieTitle)) + "|" + strings.ToLower(strings.TrimSpace(city))
}
