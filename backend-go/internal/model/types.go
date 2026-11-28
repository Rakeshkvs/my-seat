package model

import "fmt"

const (
	ProviderBMS      = "bms"
	ProviderDistrict = "district"
)

const (
	SeatFree        = "FREE"
	SeatSold        = "SOLD"
	SeatGangway     = "GANGWAY"
	SeatUnavailable = "UNAVAILABLE"
)

const (
	StatusActive = "ACTIVE"
	StatusPaused = "PAUSED"
	StatusEnded  = "ENDED"
)

const (
	DisplayWatching  = "WATCHING"
	DisplaySeatsOpen = "SEATS_OPEN"
	DisplayRetrying  = "RETRYING"
	DisplayFailed    = "FAILED"
	DisplayPaused    = "PAUSED"
	DisplayEnded     = "ENDED"
)

func SeatKey(areaLabel, rowLabel, displayNumber string) string {
	return fmt.Sprintf("%s|%s|%s", areaLabel, rowLabel, displayNumber)
}

type SeatRules struct {
	MinAdjacent    int  `json:"minAdjacent"`
	SkipFrontRows  int  `json:"skipFrontRows"`
	BestsellerOnly bool `json:"bestsellerOnly"`
}

func (r SeatRules) Normalize() SeatRules {
	if r.MinAdjacent < 1 {
		r.MinAdjacent = 1
	}
	if r.SkipFrontRows < 0 {
		r.SkipFrontRows = 0
	} else if r.SkipFrontRows > 10 {
		r.SkipFrontRows = 10
	}
	return r
}

type MatchedBlock struct {
	Key           string   `json:"key"`
	AreaLabel     string   `json:"areaLabel"`
	RowLabel      string   `json:"rowLabel"`
	Seats         []string `json:"seats"`
	SeatCount     int      `json:"seatCount"`
	HasBestseller bool     `json:"hasBestseller"`
	Price         float64  `json:"price"`
}

type SeatCell struct {
	ColumnIndex   int    `json:"columnIndex"`
	DisplayNumber string `json:"displayNumber"`
	State         string `json:"state"`
	IsBestseller  bool   `json:"isBestseller"`
}

type SeatRow struct {
	AreaLabel      string     `json:"areaLabel"`
	RowLabel       string     `json:"rowLabel"`
	ScreenRowIndex int        `json:"screenRowIndex"`
	AisleGapAfter  bool       `json:"aisleGapAfter"`
	Price          float64    `json:"price"`
	Cells          []SeatCell `json:"cells"`
}

type NormalizedSeatMap struct {
	Rows               []SeatRow `json:"rows"`
	MaxColumns         int       `json:"maxColumns"`
	HasUnknownStatuses bool      `json:"hasUnknownStatuses"`
	UnknownStatusCodes []string  `json:"unknownStatusCodes"`
	FetchedAtMs        int64     `json:"fetchedAtMs"`
}

type HandoffInfo struct {
	BMSEventCode         string `json:"bmsEventCode"`
	BMSVenueCode         string `json:"bmsVenueCode"`
	BMSSessionID         string `json:"bmsSessionId"`
	BMSDateCode          string `json:"bmsDateCode"`
	DistrictFrmtID       string `json:"districtFrmtId"`
	DistrictContentID    string `json:"districtContentId"`
	DistrictEncSessionID string `json:"districtEncSessionId"`
}

// TrackedShow is the internal database and scheduler model for a monitored showtime.
type TrackedShow struct {
	ShowID              string
	Provider            string
	MovieTitle          string
	MovieID             string
	ContentID           string
	City                string
	CitySlug            string
	CityID              int
	RegionCode          string
	VenueName           string
	VenueCode           string
	SessionID           string
	ProviderID          string
	MovieCode           string
	FormatCode          string
	EncSessionID        string
	ShowTimeMs          int64
	ShowDate            string
	DateCode            string
	Format              string
	Language            string
	AreaPrices          map[string]float64
	ConsecutiveFailures int
	FailureAlertSent    bool
	LastCheckedMs       int64
	LastHttpStatus      int
	LastError           string
	NextPollMs          int64
	CachedSeatMap       *NormalizedSeatMap
}

// Watch is the internal database model for a user watch on a tracked showtime.
type Watch struct {
	ID                   string
	ShowID               string
	MovieGroupKey        string
	Rules                SeatRules
	Status               string
	Priority             bool
	LastAlertedBlockKeys []string
	BaselineCaptured     bool
	KnownFreeSeatKeys    []string
	NotifiedSeatKeys     []string
	CreatedAtMs          int64
	UpdatedAtMs          int64
}

type WatchDTO struct {
	ID                  string         `json:"id"`
	ShowID              string         `json:"showId"`
	Provider            string         `json:"provider"`
	MovieGroupKey       string         `json:"movieGroupKey"`
	MovieTitle          string         `json:"movieTitle"`
	City                string         `json:"city"`
	CitySlug            string         `json:"citySlug"`
	VenueName           string         `json:"venueName"`
	VenueCode           string         `json:"venueCode"`
	SessionID           string         `json:"sessionId"`
	ShowTimeMs          int64          `json:"showTimeMs"`
	ShowTimeIST         string         `json:"showTimeIst"`
	Format              string         `json:"format"`
	Language            string         `json:"language"`
	Rules               SeatRules      `json:"rules"`
	Status              string         `json:"status"`
	DisplayState        string         `json:"displayState"`
	Priority            bool           `json:"priority"`
	FreeSeatCount       int            `json:"freeSeatCount"`
	MatchedBlocks       []MatchedBlock `json:"matchedBlocks"`
	MatchSummary        string         `json:"matchSummary"`
	BaselineCaptured    bool           `json:"baselineCaptured"`
	NotifiedSeatKeys    []string       `json:"notifiedSeatKeys"`
	LastCheckedMs       int64          `json:"lastCheckedMs"`
	LastHTTPStatus      int            `json:"lastHttpStatus"`
	LastError           string         `json:"lastError"`
	ConsecutiveFailures int            `json:"consecutiveFailures"`
	HasUnknownStatuses  bool           `json:"hasUnknownStatuses"`
	Handoff             HandoffInfo    `json:"handoff"`
}

type ProviderHealthDTO struct {
	Provider           string  `json:"provider"`
	ThrottleMultiplier float64 `json:"throttleMultiplier"`
	CooldownUntilMs    int64   `json:"cooldownUntilMs"`
	LastHTTPStatus     int     `json:"lastHttpStatus"`
	LastSuccessMs      int64   `json:"lastSuccessMs"`
	LastError          string  `json:"lastError"`
	TokensRemaining    float64 `json:"tokensRemaining"`
	RateLimitPerMin    int     `json:"rateLimitPerMin"`
	HasCookieOverride  bool    `json:"hasCookieOverride"`
	RecentStatuses     []int   `json:"recentStatuses"`
}

type CityDTO struct {
	ID         int    `json:"id,omitempty"`
	Name       string `json:"name"`
	Slug       string `json:"slug"`
	RegionCode string `json:"regionCode"`
}

type CinemaDTO struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Address string `json:"address"`
}

type DiscoverCinemasResponse struct {
	Cinemas []CinemaDTO `json:"cinemas"`
}

type ShowtimeWatch struct {
	ID               string
	Provider         string
	MovieGroupKey    string
	MovieTitle       string
	MovieID          string
	ContentID        string
	City             string
	CitySlug         string
	CityID           int
	VenueCode        string
	VenueName        string
	ShowDate         string
	KnownSessionIDs  []string
	BaselineCaptured bool
	NewShows         []string
	Status           string
	LastCheckedMs    int64
	LastError        string
	NextPollMs       int64
	CreatedAtMs      int64
	UpdatedAtMs      int64
}

type ShowtimeWatchDTO struct {
	ID                string   `json:"id"`
	Provider          string   `json:"provider"`
	MovieGroupKey     string   `json:"movieGroupKey"`
	MovieTitle        string   `json:"movieTitle"`
	MovieID           string   `json:"movieId"`
	ContentID         string   `json:"contentId"`
	City              string   `json:"city"`
	CitySlug          string   `json:"citySlug"`
	CityID            int      `json:"cityId"`
	VenueCode         string   `json:"venueCode"`
	VenueName         string   `json:"venueName"`
	ShowDate          string   `json:"showDate"`
	KnownSessionCount int      `json:"knownSessionCount"`
	NewShows          []string `json:"newShows"`
	Status            string   `json:"status"`
	LastCheckedMs     int64    `json:"lastCheckedMs"`
	LastError         string   `json:"lastError"`
}

type CreateShowtimeWatchRequest struct {
	Provider        string   `json:"provider"`
	MovieTitle      string   `json:"movieTitle"`
	MovieID         string   `json:"movieId"`
	ContentID       string   `json:"contentId"`
	City            string   `json:"city"`
	CitySlug        string   `json:"citySlug"`
	CityID          int      `json:"cityId"`
	VenueCode       string   `json:"venueCode"`
	VenueName       string   `json:"venueName"`
	ShowDate        string   `json:"showDate"`
	KnownSessionIDs []string `json:"knownSessionIds"`
}

type ShowtimeWatchResponse struct {
	Watch ShowtimeWatchDTO `json:"watch"`
}

type DiscoveredMovieDTO struct {
	Provider  string `json:"provider"`
	MovieID   string `json:"movieId"`
	ContentID string `json:"contentId"`
	Title     string `json:"title"`
	Language  string `json:"language"`
	Genre     string `json:"genre"`
	Format    string `json:"format"`
	PosterURL string `json:"posterUrl"`
	CTAURL    string `json:"ctaUrl"`
}

type DiscoveredShowtimeDTO struct {
	Provider     string             `json:"provider"`
	MovieTitle   string             `json:"movieTitle"`
	MovieID      string             `json:"movieId"`
	ContentID    string             `json:"contentId"`
	City         string             `json:"city"`
	CitySlug     string             `json:"citySlug"`
	CityID       int                `json:"cityId"`
	RegionCode   string             `json:"regionCode"`
	VenueName    string             `json:"venueName"`
	VenueCode    string             `json:"venueCode"`
	SessionID    string             `json:"sessionId"`
	ProviderID   string             `json:"providerId"`
	MovieCode    string             `json:"movieCode"`
	FormatCode   string             `json:"formatCode"`
	EncSessionID string             `json:"encSessionId"`
	ShowTimeMs   int64              `json:"showTimeMs"`
	ShowTimeIST  string             `json:"showTimeIst"`
	ShowDate     string             `json:"showDate"`
	DateCode     string             `json:"dateCode"`
	Format       string             `json:"format"`
	Language     string             `json:"language"`
	ScreenNote   string             `json:"screenNote,omitempty"`
	AreaPrices   map[string]float64 `json:"areaPrices"`
}

// REST API request/response DTOs.

type HealthResponse struct {
	Ok        bool  `json:"ok"`
	UptimeSec int64 `json:"uptimeSec"`
}

type OkResponse struct {
	Ok bool `json:"ok"`
}

type DeviceTokenRequest struct {
	Token string `json:"token"`
}

type StateResponse struct {
	ServerTimeMs    int64                        `json:"serverTimeMs"`
	UptimeSec       int64                        `json:"uptimeSec"`
	Watches         []WatchDTO                   `json:"watches"`
	ShowtimeWatches []ShowtimeWatchDTO           `json:"showtimeWatches"`
	Providers       map[string]ProviderHealthDTO `json:"providers"`
}

type DiscoverCitiesResponse struct {
	Cities []CityDTO `json:"cities"`
}

type DiscoverMoviesResponse struct {
	Movies []DiscoveredMovieDTO `json:"movies"`
}

type ChildFormatDTO struct {
	EventCode string `json:"eventCode"`
	Language  string `json:"language"`
	Format    string `json:"format"`
	Title     string `json:"title"`
}

type DiscoverShowtimesResponse struct {
	MovieTitle string                  `json:"movieTitle"`
	Dates      []string                `json:"dates"`
	Showtimes  []DiscoveredShowtimeDTO `json:"showtimes"`
	Formats    []ChildFormatDTO        `json:"formats,omitempty"`
}

type BMSParseMoviesRequest struct {
	Pages      []string `json:"pages"`
	RegionSlug string   `json:"regionSlug"`
}

type BMSParseMoviesResponse struct {
	Movies       []DiscoveredMovieDTO `json:"movies"`
	NextScrollID string               `json:"nextScrollId"`
	NextPageID   int                  `json:"nextPageId"`
}

type BMSParseShowtimesRequest struct {
	Kind       string `json:"kind"`
	RawJSON    string `json:"rawJson"`
	City       string `json:"city"`
	CitySlug   string `json:"citySlug"`
	RegionCode string `json:"regionCode"`
}

type BMSParseShowtimesResponse struct {
	MovieTitle string                  `json:"movieTitle"`
	Dates      []string                `json:"dates"`
	Showtimes  []DiscoveredShowtimeDTO `json:"showtimes"`
	Formats    []ChildFormatDTO        `json:"formats,omitempty"`
}

type BMSParseRegionsRequest struct {
	RawJSON string `json:"rawJson"`
}

type BMSParseRegionsResponse struct {
	Cities []CityDTO `json:"cities"`
}

type ResolveShareRequest struct {
	URL      string `json:"url"`
	City     string `json:"city"`
	CitySlug string `json:"citySlug"`
	RawJSON  string `json:"rawJson"`
}

type ResolveShareResponse struct {
	Provider   string                  `json:"provider"`
	Kind       string                  `json:"kind"`
	MovieTitle string                  `json:"movieTitle"`
	EventCode  string                  `json:"eventCode"`
	VenueCode  string                  `json:"venueCode"`
	DateCode   string                  `json:"dateCode"`
	CitySlug   string                  `json:"citySlug,omitempty"`
	Dates      []string                `json:"dates"`
	Showtimes  []DiscoveredShowtimeDTO `json:"showtimes"`
}

type BulkCreateWatchesRequest struct {
	Shows    []DiscoveredShowtimeDTO `json:"shows"`
	Rules    SeatRules               `json:"rules"`
	Priority bool                    `json:"priority"`
}

type BulkCreateWatchesResponse struct {
	Watches []WatchDTO `json:"watches"`
}

type UpdateWatchRequest struct {
	Rules    *SeatRules `json:"rules,omitempty"`
	Status   *string    `json:"status,omitempty"`
	Priority *bool      `json:"priority,omitempty"`
}

type UpdateWatchResponse struct {
	Watch WatchDTO `json:"watch"`
}

type StopAllWatchesResponse struct {
	StoppedCount int `json:"stoppedCount"`
}

type SeatMapResponse struct {
	Watch   WatchDTO           `json:"watch"`
	SeatMap *NormalizedSeatMap `json:"seatMap"`
}

type CheckNowResponse struct {
	Watch   WatchDTO           `json:"watch"`
	SeatMap *NormalizedSeatMap `json:"seatMap"`
	Error   string             `json:"error"`
}

type UpdateCookiesRequest struct {
	Provider string `json:"provider"`
	Cookie   string `json:"cookie"`
}
