package bms

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"myseat/internal/model"
)

func readFixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "testdata", name))
	if err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}
	return b
}

func TestParseSeatLayout_ACAS_40654(t *testing.T) {
	raw := readFixture(t, "bms_seatlayout_ACAS_40654.json")
	var env struct {
		BookMyShow struct {
			StrData string `json:"strData"`
		} `json:"BookMyShow"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		t.Fatalf("unmarshal fixture: %v", err)
	}

	prices := map[string]float64{
		"0000000005": 350.0,
		"0000000003": 295.0,
	}
	seatMap, err := ParseSeatLayout(env.BookMyShow.StrData, prices, 1795869000000)
	if err != nil {
		t.Fatalf("ParseSeatLayout: %v", err)
	}

	if got, want := len(seatMap.Rows), 18; got != want {
		t.Fatalf("real row count = %d, want %d", got, want)
	}
	if seatMap.Rows[0].AreaLabel != "SEMI RECLINERS" || seatMap.Rows[0].RowLabel != "A" {
		t.Fatalf("first row = %s %s, want SEMI RECLINERS A", seatMap.Rows[0].AreaLabel, seatMap.Rows[0].RowLabel)
	}
	if got, want := seatMap.Rows[0].ScreenRowIndex, 17; got != want {
		t.Fatalf("SEMI RECLINERS A ScreenRowIndex = %d, want %d", got, want)
	}
	if got, want := seatMap.Rows[0].Price, 350.0; got != want {
		t.Fatalf("SEMI RECLINERS A Price = %v, want %v", got, want)
	}

	lastRow := seatMap.Rows[len(seatMap.Rows)-1]
	if lastRow.AreaLabel != "GOLD" || lastRow.RowLabel != "T" {
		t.Fatalf("last row = %s %s, want GOLD T", lastRow.AreaLabel, lastRow.RowLabel)
	}
	if got, want := lastRow.ScreenRowIndex, 0; got != want {
		t.Fatalf("GOLD T ScreenRowIndex = %d, want %d", got, want)
	}
	if got, want := lastRow.Price, 295.0; got != want {
		t.Fatalf("GOLD T Price = %v, want %v", got, want)
	}

	gapRows := map[string]bool{}
	freeCount, soldCount := 0, 0
	for _, r := range seatMap.Rows {
		if r.AisleGapAfter {
			gapRows[r.RowLabel] = true
		}
		for _, c := range r.Cells {
			switch c.State {
			case model.SeatFree:
				freeCount++
			case model.SeatSold:
				soldCount++
			}
		}
	}
	if !gapRows["F"] || !gapRows["Q"] || len(gapRows) != 2 {
		t.Fatalf("aisleGapAfter rows = %v, want F and Q only", gapRows)
	}
	if freeCount != 197 {
		t.Fatalf("free seats = %d, want 197", freeCount)
	}
	if soldCount != 124 {
		t.Fatalf("sold seats = %d, want 124", soldCount)
	}
	if seatMap.HasUnknownStatuses || len(seatMap.UnknownStatusCodes) != 0 {
		t.Fatalf("unexpected unknown statuses: %v %v", seatMap.HasUnknownStatuses, seatMap.UnknownStatusCodes)
	}
}

func TestParseSeatLayout_SyntheticStatusesAndFailures(t *testing.T) {
	strData := "VIP:A:0000000001:1:N:0||1:A:A401+01:A302+02:A703+03:A804+04:A905+05:AX06+06:A000+00:AX07+07|2:-:A000+00:A000+00:A000+00:A000+00:A000+00:A000+00:A000+00:A000+00|3:B:A000+00:A000+00:A000+00:A000+00:A000+00:A000+00:A000+00:A000+00"
	sm, err := ParseSeatLayout(strData, map[string]float64{"VIP": 500.0}, 1000)
	if err != nil {
		t.Fatalf("ParseSeatLayout synthetic: %v", err)
	}
	if len(sm.Rows) != 1 {
		t.Fatalf("got %d rows, want 1 (all-zero row B skipped)", len(sm.Rows))
	}
	cells := sm.Rows[0].Cells
	if cells[0].State != model.SeatFree || !cells[0].IsBestseller {
		t.Fatalf("status 4 cell = %+v, want FREE+bestseller", cells[0])
	}
	for _, idx := range []int{1, 2, 3, 4} {
		if cells[idx].State != model.SeatSold {
			t.Fatalf("cell[%d] = %+v, want SOLD", idx, cells[idx])
		}
	}
	if cells[5].State != model.SeatUnavailable {
		t.Fatalf("unknown cell = %+v, want UNAVAILABLE", cells[5])
	}
	if cells[6].State != model.SeatGangway {
		t.Fatalf("gangway cell = %+v, want GANGWAY", cells[6])
	}
	if !sm.HasUnknownStatuses || len(sm.UnknownStatusCodes) != 1 || sm.UnknownStatusCodes[0] != "X" {
		t.Fatalf("unknown codes = %v, want [X]", sm.UnknownStatusCodes)
	}
	if sm.Rows[0].Price != 500.0 {
		t.Fatalf("fallback price by area label = %v, want 500", sm.Rows[0].Price)
	}

	if _, err := ParseSeatLayout("VIP:A:0001:1||1:-:A000+00", nil, 0); err == nil {
		t.Fatalf("expected error when 0 real rows decoded")
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"BookMyShow":{"blnSuccess":"false","intException":"1","strException":"Generic error","intExceptionEx":"-999","strData":""}}`))
	}))
	defer srv.Close()

	c := NewClient()
	c.SetBaseURL(srv.URL)
	_, _, _, showEnded, err := c.FetchSeatLayout(context.Background(), "ACAS", "40654", nil)
	if err == nil || showEnded {
		t.Fatalf("expected generic error with showEnded=false, got showEnded=%v err=%v", showEnded, err)
	}
}

func TestFetchSeatLayout_ExpiredAnd429AndHeaders(t *testing.T) {
	okFixture := readFixture(t, "bms_seatlayout_ACAS_40654.json")
	expiredWrap := readFixture(t, "bms_seatlayout_expired.json")
	var wrapped struct {
		HTTPStatus int             `json:"httpStatus"`
		Body       json.RawMessage `json:"body"`
	}
	if err := json.Unmarshal(expiredWrap, &wrapped); err != nil {
		t.Fatalf("unmarshal expired fixture: %v", err)
	}

	var mode string
	var gotUA, gotCookie, gotCommand, gotVenue, gotSession string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUA = r.Header.Get("User-Agent")
		gotCookie = r.Header.Get("Cookie")
		if err := r.ParseMultipartForm(1 << 20); err == nil {
			gotCommand = r.FormValue("strCommand")
			gotVenue = r.FormValue("strVenueCode")
			gotSession = r.FormValue("strParam1")
		}
		switch mode {
		case "ok":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(okFixture)
		case "expired":
			w.WriteHeader(wrapped.HTTPStatus)
			_, _ = w.Write(wrapped.Body)
		case "429":
			w.Header().Set("Retry-After", "3540")
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"BookMyShow":{"blnSuccess":"false","intException":"-1","strException":"Too Many Requests","intExceptionEx":"-429","strData":[{}]}}`))
		}
	}))
	defer srv.Close()

	c := NewClient()
	c.SetBaseURL(srv.URL)
	c.SetCookieOverride("bms_cookie=abc123")
	if !c.HasCookieOverride() {
		t.Fatalf("expected HasCookieOverride() == true")
	}

	mode = "ok"
	seatMap, status, retryAfter, showEnded, err := c.FetchSeatLayout(context.Background(), "ACAS", "40654", map[string]float64{"0000000005": 350, "0000000003": 295})
	if err != nil || showEnded || status != 200 || retryAfter != 0 || len(seatMap.Rows) != 18 {
		t.Fatalf("ok: status=%d showEnded=%v retryAfter=%v rows=%d err=%v", status, showEnded, retryAfter, len(seatMap.Rows), err)
	}

	mode = "expired"
	_, status, _, showEnded, err = c.FetchSeatLayout(context.Background(), "ACAS", "40654", nil)
	if err == nil || !showEnded || status != 200 {
		t.Fatalf("expired: status=%d showEnded=%v err=%v, want 200 true err", status, showEnded, err)
	}
	if gotUA != "okhttp/4.12.0" || gotCookie != "bms_cookie=abc123" || gotCommand != "GETSEATLAYOUT" || gotVenue != "ACAS" || gotSession != "40654" {
		t.Fatalf("unexpected request fields ua=%q cookie=%q cmd=%q venue=%q sess=%q", gotUA, gotCookie, gotCommand, gotVenue, gotSession)
	}

	mode = "429"
	_, status, retryAfter, showEnded, err = c.FetchSeatLayout(context.Background(), "ACAS", "40654", nil)
	if err == nil || showEnded || status != 429 || retryAfter != 3540*time.Second {
		t.Fatalf("429: status=%d retryAfter=%v showEnded=%v err=%v", status, retryAfter, showEnded, err)
	}
	if got := parseRetryAfter("31536000", time.Now()); got != maxRetryAfter {
		t.Fatalf("parseRetryAfter huge secs = %v, want %v", got, maxRetryAfter)
	}
	if got := parseRetryAfter("999999999999999999", time.Now()); got != maxRetryAfter {
		t.Fatalf("parseRetryAfter overflow secs = %v, want %v", got, maxRetryAfter)
	}
}

func TestParseDiscoverRegions(t *testing.T) {
	raw := readFixture(t, "bms_discover_regions.json")
	cities, err := ParseDiscoverRegions(raw)
	if err != nil {
		t.Fatalf("ParseDiscoverRegions: %v", err)
	}
	if len(cities) < 100 {
		t.Fatalf("expected many cities, got %d", len(cities))
	}
	foundHyd := false
	for _, c := range cities {
		if c.RegionCode == "HYD" && c.Slug == "hyderabad" && c.Name == "Hyderabad" {
			foundHyd = true
			break
		}
	}
	if !foundHyd {
		t.Fatalf("Hyderabad (HYD, hyderabad) not found in regions")
	}
}

func TestParseDiscoverMovies(t *testing.T) {
	p1 := readFixture(t, "bms_discover_movies_hyderabad_p1.json")
	p2 := readFixture(t, "bms_discover_movies_hyderabad_p2.json")

	movies, nextScrollID, nextPageID, err := ParseDiscoverMovies([][]byte{p1, p2}, "hyderabad")
	if err != nil {
		t.Fatalf("ParseDiscoverMovies: %v", err)
	}
	if got, want := len(movies), 34; got != want {
		t.Fatalf("unique movies = %d, want %d", got, want)
	}
	if nextScrollID == "" {
		t.Fatalf("expected non-empty nextScrollID")
	}
	if got, want := nextPageID, 3; got != want {
		t.Fatalf("nextPageID = %d, want %d", got, want)
	}
	for _, m := range movies {
		if m.MovieID == "" || m.MovieID == "COMING_SOON_MOBILE" {
			t.Fatalf("unexpected movie entry: %+v", m)
		}
	}
}

func TestFetchSeatLayout_SoldOutCode2(t *testing.T) {
	bodies := []string{
		`{"BookMyShow":{"blnSuccess":"false","intException":"1","strException":"Sorry! Those seats may have been sold out","intExceptionEx":"2","strData":""}}`,
		`{"BookMyShow":{"blnSuccess":"false","intException":"1","strException":"Seats Sold Out","intExceptionEx":"99","strData":""}}`,
	}
	var idx int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(bodies[idx]))
	}))
	defer srv.Close()

	c := NewClient()
	c.SetBaseURL(srv.URL)
	for i := range bodies {
		idx = i
		sm, status, retryAfter, showEnded, err := c.FetchSeatLayout(context.Background(), "ACAS", "40654", nil)
		if err != nil {
			t.Fatalf("case %d: expected nil err on sold out, got %v", i, err)
		}
		if status != http.StatusOK || retryAfter != 0 || showEnded {
			t.Fatalf("case %d: status=%d retryAfter=%v showEnded=%v, want 200/0/false", i, status, retryAfter, showEnded)
		}
		if sm == nil || sm.Rows == nil || len(sm.Rows) != 0 || sm.UnknownStatusCodes == nil || len(sm.UnknownStatusCodes) != 0 {
			t.Fatalf("case %d: expected clean empty NormalizedSeatMap, got %+v", i, sm)
		}
	}
}

func TestParseShowtimesByEvent(t *testing.T) {
	raw := readFixture(t, "bms_showtimes_ET00506990_20261128.json")
	title, dates, showtimes, formats, err := ParseShowtimesByEvent(raw, "Hyderabad", "hyderabad", "HYD")
	if err != nil {
		t.Fatalf("ParseShowtimesByEvent: %v", err)
	}
	if title != "ENE Repeat" {
		t.Fatalf("title = %q, want ENE Repeat", title)
	}
	if len(dates) != 6 || dates[0] != "20261128" {
		t.Fatalf("dates = %v, want 6 enabled deduped dates with 20261128 first", dates)
	}
	if len(formats) != 2 {
		t.Fatalf("formats = %+v, want 2 ChildEvents (2D + EPIQ)", formats)
	}
	if formats[0].EventCode != "ET00506990" || formats[0].Format != "2D" || formats[0].Language != "Telugu" {
		t.Fatalf("formats[0] = %+v", formats[0])
	}
	if formats[1].EventCode != "ET00526327" || formats[1].Format != "EPIQ" || formats[1].Title != "ENE Repeat (EPIQ)" {
		t.Fatalf("formats[1] = %+v", formats[1])
	}

	wantMs := time.Date(2026, 11, 28, 19, 20, 0, 0, model.ISTLocation()).UnixMilli()
	var found *model.DiscoveredShowtimeDTO
	for i := range showtimes {
		if showtimes[i].VenueCode == "ACAS" && showtimes[i].SessionID == "40654" {
			found = &showtimes[i]
			break
		}
	}
	if found == nil {
		t.Fatalf("ACAS session 40654 not found")
	}
	if found.ScreenNote != "LASER DOLBY DIGITAL 7.1" {
		t.Fatalf("ACAS 40654 ScreenNote = %q, want LASER DOLBY DIGITAL 7.1", found.ScreenNote)
	}
	if found.VenueName != "AAA Cinemas: Ameerpet" {
		t.Fatalf("VenueName = %q", found.VenueName)
	}
	if found.ShowTimeMs != wantMs {
		t.Fatalf("ShowTimeMs = %d, want %d", found.ShowTimeMs, wantMs)
	}
	if found.ShowDate != "2026-11-28" || found.ShowTimeIST != "07:20 PM" {
		t.Fatalf("ShowDate=%q ShowTimeIST=%q", found.ShowDate, found.ShowTimeIST)
	}
	if found.AreaPrices["0000000005"] != 350.0 || found.AreaPrices["0000000003"] != 295.0 {
		t.Fatalf("AreaPrices = %v", found.AreaPrices)
	}
}

func TestParseShowtimesByEvent_DedupDatesAndEmptyEventCodeFallback(t *testing.T) {
	raw := []byte(`{
		"ShowDatesArray": [
			{"DateCode": "20261128"},
			{"DateCode": "20261128"},
			{"DateCode": "20261129"}
		],
		"ShowDetails": [{
			"Event": {
				"EventTitle": "Test Movie",
				"ChildEvents": [
					{"EventCode": "ET001", "EventTitle": "Test Movie", "EventLang": "Telugu", "EventDimension": "2D"},
					{"EventCode": "ET001", "EventTitle": "Test Movie", "EventLang": "Telugu", "EventDimension": "2D"},
					{"EventCode": "ET002", "EventTitle": "Test Movie (IMAX)", "EventLang": "Telugu", "EventDimension": "IMAX 2D"}
				]
			},
			"Venues": [{
				"VenueCode": "V1",
				"VenueName": "Test Cinema",
				"ShowTimes": [{
					"EventCode": "",
					"SessionId": "101",
					"ShowDateCode": "20261128",
					"ShowTimeCode": "1830",
					"Categories": [{"AreaCatCode": "A1", "CurPrice": "200.00", "PriceDesc": "GOLD"}]
				}]
			}]
		}]
	}`)

	_, dates, showtimes, formats, err := ParseShowtimesByEvent(raw, "Hyderabad", "hyderabad", "HYD")
	if err != nil {
		t.Fatalf("ParseShowtimesByEvent: %v", err)
	}
	if len(dates) != 2 || dates[0] != "20261128" || dates[1] != "20261129" {
		t.Fatalf("dates = %v, want [20261128 20261129]", dates)
	}
	if len(formats) != 2 || formats[0].EventCode != "ET001" || formats[1].EventCode != "ET002" {
		t.Fatalf("formats = %+v, want 2 deduped formats", formats)
	}
	if len(showtimes) != 1 || showtimes[0].MovieID != "ET001" || showtimes[0].Format != "2D" {
		t.Fatalf("showtime fallback = %+v, want MovieID=ET001 Format=2D", showtimes)
	}
}

func TestParseShowtimesByEvent_EmptyShowDetailsWithDisabledDates(t *testing.T) {
	raw := []byte(`{
		"ShowDetails": [],
		"ShowDatesArray": [
			{"DateCode": "20261128", "isDisabled": true},
			{"DateCode": "20261129", "isDisabled": true}
		],
		"AllShowDatesDisabled": true
	}`)
	title, dates, showtimes, formats, err := ParseShowtimesByEvent(raw, "Chennai", "chennai", "CHEN")
	if err != nil {
		t.Fatalf("expected nil error for empty ShowDetails, got %v", err)
	}
	if title != "" || len(dates) != 0 || len(showtimes) != 0 || len(formats) != 0 {
		t.Fatalf("expected empty result, got title=%q dates=%v shows=%d fmts=%d", title, dates, len(showtimes), len(formats))
	}
	if _, _, _, _, err := ParseShowtimesByEvent([]byte(`{"data":{}}`), "Chennai", "chennai", "CHEN"); err == nil {
		t.Fatal("expected error for non-byevent JSON")
	}
}

func TestParseSeatLayoutPrimary(t *testing.T) {
	raw := readFixture(t, "bms_seatlayout_primary.json")
	title, dates, showtimes, err := ParseSeatLayoutPrimary(raw, "Hyderabad", "hyderabad", "HYD")
	if err != nil {
		t.Fatalf("ParseSeatLayoutPrimary: %v", err)
	}
	if title != "ENE Repeat" {
		t.Fatalf("title = %q", title)
	}
	if len(dates) != 1 || dates[0] != "20261128" {
		t.Fatalf("dates = %v", dates)
	}
	if len(showtimes) != 2 {
		t.Fatalf("showtimes len = %d, want 2", len(showtimes))
	}
	st := showtimes[0]
	if st.VenueCode != "ACAS" || st.SessionID != "40654" {
		t.Fatalf("showtime[0] = %+v", st)
	}
	if st.AreaPrices["0000000005"] != 350.0 || st.AreaPrices["0000000003"] != 295.0 {
		t.Fatalf("AreaPrices = %v", st.AreaPrices)
	}
}

func TestParseSeatLayoutPrimary_RejectsByEventJSON(t *testing.T) {
	byEventRaw := readFixture(t, "bms_showtimes_ET00506990_20261128.json")
	if _, _, _, err := ParseSeatLayoutPrimary(byEventRaw, "Hyderabad", "hyderabad", "HYD"); err == nil {
		t.Fatal("expected ParseSeatLayoutPrimary to return an error when given byevent JSON")
	}
}

func TestParseShareURL(t *testing.T) {
	tests := []struct {
		name      string
		url       string
		wantKind  string
		wantEvent string
		wantVenue string
		wantSess  string
		wantDate  string
		wantCity  string
		wantErr   bool
	}{
		{
			name:      "seat-layout",
			url:       "https://in.bookmyshow.com/seat-layout/ET00506990/ACAS/40654/20261128",
			wantKind:  "show",
			wantEvent: "ET00506990",
			wantVenue: "ACAS",
			wantSess:  "40654",
			wantDate:  "20261128",
		},
		{
			name:      "movie-direct",
			url:       "https://in.bookmyshow.com/hyderabad/movies/ene-repeat/ET00506990",
			wantKind:  "movie",
			wantEvent: "ET00506990",
			wantCity:  "hyderabad",
		},
		{
			name:      "movie-buytickets",
			url:       "https://in.bookmyshow.com/movies/hyderabad/ene-repeat/buytickets/ET00506990/20261128",
			wantKind:  "movie",
			wantEvent: "ET00506990",
			wantDate:  "20261128",
			wantCity:  "hyderabad",
		},
		{
			name:      "cinema",
			url:       "https://in.bookmyshow.com/buytickets/aaa-cinemas-ameerpet/cinema-hyderabad-ACAS-MT/20261128",
			wantKind:  "cinema",
			wantVenue: "ACAS",
			wantDate:  "20261128",
			wantCity:  "hyderabad",
		},
		{
			name:      "cinema-hyphenated-city",
			url:       "https://in.bookmyshow.com/buytickets/pvr-select/cinema-delhi-ncr-PVRS-MT/20261128",
			wantKind:  "cinema",
			wantVenue: "PVRS",
			wantDate:  "20261128",
			wantCity:  "delhi-ncr",
		},
		{
			name:     "shortlink",
			url:      "https://bookmy.show/abc123",
			wantKind: "shortlink",
		},
		{
			name:    "unknown-host",
			url:     "https://www.district.in/movies/something",
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			kind, eventCode, venueCode, sessionID, dateCode, citySlug, err := ParseShareURL(tc.url)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error, got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected err: %v", err)
			}
			if kind != tc.wantKind || eventCode != tc.wantEvent || venueCode != tc.wantVenue || sessionID != tc.wantSess || dateCode != tc.wantDate || citySlug != tc.wantCity {
				t.Fatalf("got (%q, %q, %q, %q, %q, %q), want (%q, %q, %q, %q, %q, %q)",
					kind, eventCode, venueCode, sessionID, dateCode, citySlug,
					tc.wantKind, tc.wantEvent, tc.wantVenue, tc.wantSess, tc.wantDate, tc.wantCity)
			}
		})
	}
}
