package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"myseat/internal/engine"
	"myseat/internal/model"
	"myseat/internal/provider/bms"
	"myseat/internal/provider/district"
	"myseat/internal/store"
)

type mockPoller struct {
	mu    sync.Mutex
	calls int
	fn    func(ctx context.Context, show *model.TrackedShow) engine.PollResult
}

func (m *mockPoller) PollSeats(ctx context.Context, show *model.TrackedShow) engine.PollResult {
	m.mu.Lock()
	m.calls++
	fn := m.fn
	m.mu.Unlock()
	if fn != nil {
		return fn(ctx, show)
	}
	return engine.PollResult{}
}

func (m *mockPoller) CallCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.calls
}

type mockNotifier struct {
	mu            sync.Mutex
	seatAlerts    []string
	failAlerts    []string
	newShowAlerts []string
}

func (n *mockNotifier) SendSeatAlert(_ context.Context, watch *model.Watch, _ *model.TrackedShow, _ []model.MatchedBlock) error {
	n.mu.Lock()
	n.seatAlerts = append(n.seatAlerts, watch.ID)
	n.mu.Unlock()
	return nil
}

func (n *mockNotifier) SendFailureAlert(_ context.Context, watch *model.Watch, _ *model.TrackedShow, _ string) error {
	n.mu.Lock()
	n.failAlerts = append(n.failAlerts, watch.ID)
	n.mu.Unlock()
	return nil
}

func (n *mockNotifier) SendNewShowAlert(_ context.Context, sw *model.ShowtimeWatch, _ []string) error {
	n.mu.Lock()
	n.newShowAlerts = append(n.newShowAlerts, sw.ID)
	n.mu.Unlock()
	return nil
}

func (n *mockNotifier) SeatAlertCount() int {
	n.mu.Lock()
	defer n.mu.Unlock()
	return len(n.seatAlerts)
}

func (n *mockNotifier) NewShowAlertCount() int {
	n.mu.Lock()
	defer n.mu.Unlock()
	return len(n.newShowAlerts)
}

func readFixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "testdata", name))
	if err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}
	return b
}

func newTestEnv(t *testing.T, distAPI, distWeb string, poller engine.SeatPoller, notifier engine.Notifier) (*Server, *httptest.Server, *store.Store, *engine.Scheduler) {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "myseat_test.db")
	st, err := store.Open(dbPath)
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}

	bmsClient := bms.NewClient()
	distClient := district.NewClientWithURLs(distAPI, distWeb)
	sched := engine.NewScheduler(
		st,
		map[string]engine.SeatPoller{
			model.ProviderBMS:      poller,
			model.ProviderDistrict: poller,
		},
		notifier,
		engine.RealClock{},
	)

	srv := NewServer(st, sched, bmsClient, distClient, "secret-test-token")
	ts := httptest.NewServer(srv.Handler())

	t.Cleanup(func() {
		ts.Close()
		sched.WaitIdle()
		_ = st.Close()
	})
	return srv, ts, st, sched
}

func doReq(t *testing.T, method, targetURL, token string, body any) (*http.Response, []byte) {
	t.Helper()
	var bodyReader *bytes.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal request: %v", err)
		}
		bodyReader = bytes.NewReader(b)
	} else {
		bodyReader = bytes.NewReader(nil)
	}

	req, err := http.NewRequest(method, targetURL, bodyReader)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("do request %s %s: %v", method, targetURL, err)
	}
	defer resp.Body.Close()

	var buf bytes.Buffer
	_, _ = buf.ReadFrom(resp.Body)
	return resp, buf.Bytes()
}

func TestAPI_AuthAndHealth(t *testing.T) {
	poller := &mockPoller{}
	notifier := &mockNotifier{}
	_, ts, _, _ := newTestEnv(t, "http://127.0.0.1:0", "", poller, notifier)

	// /health is unauthenticated
	resp, raw := doReq(t, http.MethodGet, ts.URL+"/health", "", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /health status = %d, body = %s", resp.StatusCode, string(raw))
	}
	var health model.HealthResponse
	if err := json.Unmarshal(raw, &health); err != nil || !health.Ok {
		t.Fatalf("invalid health response: %s (%v)", string(raw), err)
	}

	// /api/state requires Bearer token
	resp, raw = doReq(t, http.MethodGet, ts.URL+"/api/state", "", nil)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("GET /api/state without token = %d, want 401", resp.StatusCode)
	}

	resp, _ = doReq(t, http.MethodGet, ts.URL+"/api/state", "wrong-token", nil)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("GET /api/state wrong token = %d, want 401", resp.StatusCode)
	}

	resp, raw = doReq(t, http.MethodGet, ts.URL+"/api/state", "secret-test-token", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/state valid token = %d, body = %s", resp.StatusCode, string(raw))
	}
	var state model.StateResponse
	if err := json.Unmarshal(raw, &state); err != nil {
		t.Fatalf("decode state: %v", err)
	}
	if _, ok := state.Providers[model.ProviderBMS]; !ok {
		t.Fatalf("missing bms provider health")
	}
	if _, ok := state.Providers[model.ProviderDistrict]; !ok {
		t.Fatalf("missing district provider health")
	}
	if !bytes.Contains(raw, []byte(`"watches":[]`)) ||
		!bytes.Contains(raw, []byte(`"showtimeWatches":[]`)) ||
		!bytes.Contains(raw, []byte(`"recentStatuses":[]`)) {
		t.Fatalf("expected empty non-null arrays in /api/state, got %s", string(raw))
	}
}

func TestAPI_BMSParseEndpoints_RealFixtures(t *testing.T) {
	poller := &mockPoller{}
	notifier := &mockNotifier{}
	_, ts, _, _ := newTestEnv(t, "http://127.0.0.1:0", "", poller, notifier)
	const tok = "secret-test-token"

	// 1. parse-regions
	regionsRaw := readFixture(t, "bms_discover_regions.json")
	resp, raw := doReq(t, http.MethodPost, ts.URL+"/api/bms/parse-regions", tok, model.BMSParseRegionsRequest{
		RawJSON: string(regionsRaw),
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("parse-regions status = %d, body = %s", resp.StatusCode, string(raw))
	}
	var regionsResp model.BMSParseRegionsResponse
	if err := json.Unmarshal(raw, &regionsResp); err != nil {
		t.Fatalf("unmarshal regions: %v", err)
	}
	if len(regionsResp.Cities) < 100 {
		t.Fatalf("expected >100 cities, got %d", len(regionsResp.Cities))
	}

	// 2. parse-movies
	p1 := readFixture(t, "bms_discover_movies_hyderabad_p1.json")
	p2 := readFixture(t, "bms_discover_movies_hyderabad_p2.json")
	resp, raw = doReq(t, http.MethodPost, ts.URL+"/api/bms/parse-movies", tok, model.BMSParseMoviesRequest{
		Pages:      []string{string(p1), string(p2)},
		RegionSlug: "hyderabad",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("parse-movies status = %d, body = %s", resp.StatusCode, string(raw))
	}
	var moviesResp model.BMSParseMoviesResponse
	if err := json.Unmarshal(raw, &moviesResp); err != nil {
		t.Fatalf("unmarshal movies: %v", err)
	}
	if len(moviesResp.Movies) != 34 || moviesResp.NextPageID != 3 || moviesResp.NextScrollID == "" {
		t.Fatalf("unexpected parse-movies result: count=%d nextPage=%d scroll=%q", len(moviesResp.Movies), moviesResp.NextPageID, moviesResp.NextScrollID)
	}

	// 3. parse-showtimes (byevent)
	byEventRaw := readFixture(t, "bms_showtimes_ET00506990_20261128.json")
	resp, raw = doReq(t, http.MethodPost, ts.URL+"/api/bms/parse-showtimes", tok, model.BMSParseShowtimesRequest{
		Kind:       "byevent",
		RawJSON:    string(byEventRaw),
		City:       "Hyderabad",
		CitySlug:   "hyderabad",
		RegionCode: "HYD",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("parse-showtimes byevent status = %d, body = %s", resp.StatusCode, string(raw))
	}
	var stResp model.BMSParseShowtimesResponse
	if err := json.Unmarshal(raw, &stResp); err != nil {
		t.Fatalf("unmarshal byevent: %v", err)
	}
	if stResp.MovieTitle != "ENE Repeat" || len(stResp.Showtimes) == 0 || len(stResp.Formats) != 2 {
		t.Fatalf("unexpected byevent resp: title=%q len=%d formats=%+v", stResp.MovieTitle, len(stResp.Showtimes), stResp.Formats)
	}

	// 4. parse-showtimes (primary)
	primaryRaw := readFixture(t, "bms_seatlayout_primary.json")
	resp, raw = doReq(t, http.MethodPost, ts.URL+"/api/bms/parse-showtimes", tok, model.BMSParseShowtimesRequest{
		Kind:       "primary",
		RawJSON:    string(primaryRaw),
		City:       "Hyderabad",
		CitySlug:   "hyderabad",
		RegionCode: "HYD",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("parse-showtimes primary status = %d, body = %s", resp.StatusCode, string(raw))
	}
	var primaryResp model.BMSParseShowtimesResponse
	if err := json.Unmarshal(raw, &primaryResp); err != nil {
		t.Fatalf("unmarshal primary: %v", err)
	}
	if primaryResp.MovieTitle != "ENE Repeat" || len(primaryResp.Showtimes) != 2 {
		t.Fatalf("unexpected primary resp: title=%q len=%d", primaryResp.MovieTitle, len(primaryResp.Showtimes))
	}
}

func TestAPI_DistrictDiscoveryAndResolveShare(t *testing.T) {
	citiesFix := readFixture(t, "district_v3_cities.json")
	moviesFix := readFixture(t, "district_v3_movies_hyderabad.json")
	cinemasFix := readFixture(t, "district_v3_cinemas_hyderabad.json")
	showtimesFix := readFixture(t, "district_v3_movie_showtimes.json")
	movieSSRFix := bytes.TrimPrefix(readFixture(t, "district_sessions_MV203295_20261128.json"), []byte{0xEF, 0xBB, 0xBF})
	cinemaSSRFix := readFixture(t, "district_cinema_ssr.json")

	var requestedSSRPath string
	distUpstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/":
			w.WriteHeader(http.StatusOK)
		case "/gw/consumer/movies/v3/cities":
			_, _ = w.Write(citiesFix)
		case "/gw/consumer/movies/v3/movies":
			if r.Header.Get("x-city-id") != "12" {
				t.Errorf("expected x-city-id=12 for Hyderabad, got %q", r.Header.Get("x-city-id"))
			}
			_, _ = w.Write(moviesFix)
		case "/gw/consumer/movies/v3/cinemas":
			if r.Header.Get("x-city-id") != "12" {
				t.Errorf("expected x-city-id=12 for Hyderabad cinemas, got %q", r.Header.Get("x-city-id"))
			}
			_, _ = w.Write(cinemasFix)
		case "/gw/consumer/movies/v3/movie":
			_, _ = w.Write(showtimesFix)
		case "/movies/aakasamlo-oka-tara-movie-tickets-in-hyderabad-MV203295":
			requestedSSRPath = r.URL.Path
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte(`<html><body><script id="__NEXT_DATA__" type="application/json">{"props":{"pageProps":{"movieSessions":` + string(movieSSRFix) + `}}}</script></body></html>`))
		case "/movies/bhujanga-70mm-hyderabad-CD1101585":
			requestedSSRPath = r.URL.Path
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte(`<html><body><script id="__NEXT_DATA__" type="application/json">` + string(cinemaSSRFix) + `</script></body></html>`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer distUpstream.Close()

	poller := &mockPoller{}
	notifier := &mockNotifier{}
	_, ts, _, _ := newTestEnv(t, distUpstream.URL, distUpstream.URL, poller, notifier)
	const tok = "secret-test-token"

	// Discover cities
	resp, raw := doReq(t, http.MethodGet, ts.URL+"/api/discover/cities?provider=district", tok, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("discover cities status = %d body = %s", resp.StatusCode, string(raw))
	}
	var citiesResp model.DiscoverCitiesResponse
	if err := json.Unmarshal(raw, &citiesResp); err != nil || len(citiesResp.Cities) == 0 {
		t.Fatalf("discover cities invalid: %v len=%d", err, len(citiesResp.Cities))
	}

	// Discover movies (uses cached Hyderabad -> cityId=12)
	resp, raw = doReq(t, http.MethodGet, ts.URL+"/api/discover/movies?provider=district&city=Hyderabad", tok, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("discover movies status = %d body = %s", resp.StatusCode, string(raw))
	}
	var moviesResp model.DiscoverMoviesResponse
	if err := json.Unmarshal(raw, &moviesResp); err != nil || len(moviesResp.Movies) != 27 {
		t.Fatalf("discover movies invalid: %v len=%d", err, len(moviesResp.Movies))
	}

	// Discover cinemas (uses cached Hyderabad -> cityId=12)
	resp, raw = doReq(t, http.MethodGet, ts.URL+"/api/discover/cinemas?provider=district&city=Hyderabad", tok, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("discover cinemas status = %d body = %s", resp.StatusCode, string(raw))
	}
	var cinemasResp model.DiscoverCinemasResponse
	if err := json.Unmarshal(raw, &cinemasResp); err != nil || len(cinemasResp.Cinemas) != 55 {
		t.Fatalf("discover cinemas invalid: %v len=%d", err, len(cinemasResp.Cinemas))
	}

	// Discover showtimes
	resp, raw = doReq(t, http.MethodGet, ts.URL+"/api/discover/showtimes?provider=district&city=Hyderabad&movieId=Sv5grplFiK&date=2026-11-28", tok, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("discover showtimes status = %d body = %s", resp.StatusCode, string(raw))
	}
	var distST model.DiscoverShowtimesResponse
	if err := json.Unmarshal(raw, &distST); err != nil || distST.MovieTitle != "Bhogi" || len(distST.Showtimes) != 52 {
		t.Fatalf("discover showtimes invalid: err=%v title=%q len=%d", err, distST.MovieTitle, len(distST.Showtimes))
	}

	// Resolve District movie URL missing -in-hyderabad via live SSR fetch from upstream
	// Note: District URL host must contain district.in for router dispatch, so test both rawJson with district.in and canonical builder,
	// plus test cinema SSR via rawJson and BMS share URLs.
	resp, raw = doReq(t, http.MethodPost, ts.URL+"/api/resolve-share", tok, model.ResolveShareRequest{
		URL:      "https://www.district.in/movies/aakasamlo-oka-tara-movie-tickets-MV203295",
		City:     "Hyderabad",
		CitySlug: "hyderabad",
		RawJSON:  string(movieSSRFix),
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("resolve-share district movie rawJson status=%d body=%s", resp.StatusCode, string(raw))
	}
	var resMovie model.ResolveShareResponse
	if err := json.Unmarshal(raw, &resMovie); err != nil {
		t.Fatalf("unmarshal resolve movie: %v", err)
	}
	if resMovie.Provider != model.ProviderDistrict || resMovie.Kind != "movie" || len(resMovie.Showtimes) != 130 || resMovie.CitySlug != "hyderabad" || resMovie.EventCode == "" {
		t.Fatalf("unexpected district movie resolve: %+v", resMovie)
	}

	// Live SSR fetch against httptest server via canonical www.district.in URL (rewritten to client webBaseURL)
	resp, raw = doReq(t, http.MethodPost, ts.URL+"/api/resolve-share", tok, model.ResolveShareRequest{
		URL:      "https://www.district.in/movies/aakasamlo-oka-tara-movie-tickets-MV203295",
		City:     "Hyderabad",
		CitySlug: "hyderabad",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("resolve-share live SSR status=%d body=%s", resp.StatusCode, string(raw))
	}
	if requestedSSRPath != "/movies/aakasamlo-oka-tara-movie-tickets-in-hyderabad-MV203295" {
		t.Fatalf("expected canonical -in-hyderabad path, got %q", requestedSSRPath)
	}

	// Reject SSRF host-spoofing attempts with district.in in query/subdomain or non-https scheme
	for _, badURL := range []string{
		distUpstream.URL + "/movies/aakasamlo-oka-tara-movie-tickets-MV203295?from=district.in",
		"http://169.254.169.254/latest/meta-data-CD1?district.in",
		"https://evil-district.in/movies/x-MV1",
		"http://www.district.in/movies/x-MV1",
	} {
		resp, _ = doReq(t, http.MethodPost, ts.URL+"/api/resolve-share", tok, model.ResolveShareRequest{
			URL: badURL,
		})
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("expected 400 for spoofed URL %q, got %d", badURL, resp.StatusCode)
		}
	}

	// Resolve District cinema SSR
	resp, raw = doReq(t, http.MethodPost, ts.URL+"/api/resolve-share", tok, model.ResolveShareRequest{
		URL:      "https://www.district.in/movies/bhujanga-70mm-hyderabad-CD1101585",
		City:     "Hyderabad",
		CitySlug: "hyderabad",
		RawJSON:  string(cinemaSSRFix),
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("resolve-share district cinema status=%d body=%s", resp.StatusCode, string(raw))
	}
	var resCinema model.ResolveShareResponse
	if err := json.Unmarshal(raw, &resCinema); err != nil {
		t.Fatalf("unmarshal resolve cinema: %v", err)
	}
	if resCinema.Kind != "cinema" || resCinema.MovieTitle != "Bhujanga 70mm Hyderabad" || len(resCinema.Showtimes) != 2 || resCinema.CitySlug != "hyderabad" {
		t.Fatalf("unexpected district cinema resolve: %+v", resCinema)
	}

	// Reject District seat-layout URL with 400
	resp, _ = doReq(t, http.MethodPost, ts.URL+"/api/resolve-share", tok, model.ResolveShareRequest{
		URL: "https://www.district.in/movies/seat-layout/Sv5grplFiK?encsessionid=abc",
	})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("district seat-layout resolve status = %d, want 400", resp.StatusCode)
	}

	// BMS movie URL & seat-layout URL
	resp, raw = doReq(t, http.MethodPost, ts.URL+"/api/resolve-share", tok, model.ResolveShareRequest{
		URL: "https://in.bookmyshow.com/movies/hyderabad/ene-repeat/buytickets/ET00506990/20261128",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("resolve-share bms movie status=%d body=%s", resp.StatusCode, string(raw))
	}
	var resBMSMovie model.ResolveShareResponse
	if err := json.Unmarshal(raw, &resBMSMovie); err != nil {
		t.Fatalf("unmarshal bms movie: %v", err)
	}
	if resBMSMovie.Provider != model.ProviderBMS || resBMSMovie.Kind != "movie" || resBMSMovie.EventCode != "ET00506990" || resBMSMovie.DateCode != "20261128" || resBMSMovie.CitySlug != "hyderabad" {
		t.Fatalf("unexpected bms movie resolve: %+v", resBMSMovie)
	}

	primaryRaw := readFixture(t, "bms_seatlayout_primary.json")
	resp, raw = doReq(t, http.MethodPost, ts.URL+"/api/resolve-share", tok, model.ResolveShareRequest{
		URL:      "https://in.bookmyshow.com/seat-layout/ET00506990/ACAS/40654/20261128",
		City:     "Hyderabad",
		CitySlug: "hyderabad",
		RawJSON:  string(primaryRaw),
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("resolve-share bms seat-layout status=%d body=%s", resp.StatusCode, string(raw))
	}
	var resBMSShow model.ResolveShareResponse
	if err := json.Unmarshal(raw, &resBMSShow); err != nil {
		t.Fatalf("unmarshal bms show: %v", err)
	}
	if resBMSShow.Kind != "show" || resBMSShow.EventCode != "ET00506990" || resBMSShow.VenueCode != "ACAS" || resBMSShow.DateCode != "20261128" || len(resBMSShow.Showtimes) != 2 {
		t.Fatalf("unexpected bms show resolve: %+v", resBMSShow)
	}
}

func TestAPI_WatchLifecycle_DeviceToken_And_Cookies(t *testing.T) {
	bmsSeatRaw := readFixture(t, "bms_seatlayout_ACAS_40654.json")
	var env struct {
		BookMyShow struct {
			StrData string `json:"strData"`
		} `json:"BookMyShow"`
	}
	if err := json.Unmarshal(bmsSeatRaw, &env); err != nil {
		t.Fatalf("unmarshal seat fixture: %v", err)
	}

	poller := &mockPoller{
		fn: func(_ context.Context, show *model.TrackedShow) engine.PollResult {
			sm, err := bms.ParseSeatLayout(env.BookMyShow.StrData, show.AreaPrices, time.Now().UnixMilli())
			return engine.PollResult{
				SeatMap:    sm,
				HTTPStatus: http.StatusOK,
				Err:        err,
			}
		},
	}
	notifier := &mockNotifier{}
	srv, ts, st, sched := newTestEnv(t, "http://127.0.0.1:0", "", poller, notifier)
	const tok = "secret-test-token"

	futureShowMs := time.Now().Add(2 * time.Hour).UnixMilli()
	showDTO := model.DiscoveredShowtimeDTO{
		Provider:    model.ProviderBMS,
		MovieTitle:  "ENE Repeat",
		MovieID:     "ET00506990",
		City:        "Hyderabad",
		CitySlug:    "hyderabad",
		RegionCode:  "HYD",
		VenueName:   "AAA Cinemas: Ameerpet",
		VenueCode:   "ACAS",
		SessionID:   "40654",
		ShowTimeMs:  futureShowMs,
		ShowTimeIST: "07:20 PM",
		ShowDate:    "2026-11-28",
		DateCode:    "20261128",
		Format:      "2D",
		Language:    "Telugu",
		AreaPrices:  map[string]float64{"0000000005": 350.0, "0000000003": 295.0},
	}

	// 1a. Reject showTimeMs <= 0
	badShow := showDTO
	badShow.ShowTimeMs = 0
	resp, raw := doReq(t, http.MethodPost, ts.URL+"/api/watches/bulk", tok, model.BulkCreateWatchesRequest{
		Shows: []model.DiscoveredShowtimeDTO{badShow},
		Rules: model.SeatRules{MinAdjacent: 2},
	})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("POST /api/watches/bulk with showTimeMs=0 status=%d body=%s, want 400", resp.StatusCode, string(raw))
	}

	// 1. Bulk create watches
	resp, raw = doReq(t, http.MethodPost, ts.URL+"/api/watches/bulk", tok, model.BulkCreateWatchesRequest{
		Shows:    []model.DiscoveredShowtimeDTO{showDTO},
		Rules:    model.SeatRules{MinAdjacent: 2, SkipFrontRows: 2, BestsellerOnly: false},
		Priority: true,
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("POST /api/watches/bulk status=%d body=%s", resp.StatusCode, string(raw))
	}
	var bulkResp model.BulkCreateWatchesResponse
	if err := json.Unmarshal(raw, &bulkResp); err != nil || len(bulkResp.Watches) != 1 {
		t.Fatalf("bulk create invalid: err=%v body=%s", err, string(raw))
	}
	if !bytes.Contains(raw, []byte(`"matchedBlocks":[]`)) || !bytes.Contains(raw, []byte(`"notifiedSeatKeys":[]`)) {
		t.Fatalf("expected non-null matchedBlocks & notifiedSeatKeys arrays in bulk response: %s", string(raw))
	}
	watchID := bulkResp.Watches[0].ID
	groupKey := bulkResp.Watches[0].MovieGroupKey

	// Wait for background kick from bulk create to finish if it ran
	sched.WaitIdle()

	// 2. GET /api/state
	resp, raw = doReq(t, http.MethodGet, ts.URL+"/api/state", tok, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/state status=%d", resp.StatusCode)
	}
	var stateResp model.StateResponse
	if err := json.Unmarshal(raw, &stateResp); err != nil || len(stateResp.Watches) != 1 {
		t.Fatalf("GET /api/state unexpected watches: %s", string(raw))
	}

	// 3. POST /api/watches/{id}/check-now -> captures silent baseline (0 alerts, WATCHING, BaselineCaptured=true)
	resp, raw = doReq(t, http.MethodPost, ts.URL+"/api/watches/"+watchID+"/check-now", tok, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("check-now status=%d body=%s", resp.StatusCode, string(raw))
	}
	var checkResp model.CheckNowResponse
	if err := json.Unmarshal(raw, &checkResp); err != nil {
		t.Fatalf("unmarshal check-now: %v", err)
	}
	if checkResp.Error != "" || checkResp.SeatMap == nil || len(checkResp.SeatMap.Rows) != 18 {
		t.Fatalf("unexpected check-now seatMap/err: err=%q rows=%v", checkResp.Error, checkResp.SeatMap)
	}
	if len(checkResp.Watch.MatchedBlocks) == 0 || !checkResp.Watch.BaselineCaptured || checkResp.Watch.DisplayState != model.DisplayWatching {
		t.Fatalf("expected baseline captured & WATCHING, got blocks=%d baseline=%v state=%s",
			len(checkResp.Watch.MatchedBlocks), checkResp.Watch.BaselineCaptured, checkResp.Watch.DisplayState)
	}
	if notifier.SeatAlertCount() != 0 {
		t.Fatalf("expected 0 seat alerts on baseline check-now, got %d", notifier.SeatAlertCount())
	}

	// 4. GET /api/watches/{id}/seatmap (must return cached map without calling poller!)
	callsBefore := poller.CallCount()
	resp, raw = doReq(t, http.MethodGet, ts.URL+"/api/watches/"+watchID+"/seatmap", tok, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET seatmap status=%d body=%s", resp.StatusCode, string(raw))
	}
	if poller.CallCount() != callsBefore {
		t.Fatalf("GET seatmap should not invoke poller")
	}
	var smResp model.SeatMapResponse
	if err := json.Unmarshal(raw, &smResp); err != nil || smResp.SeatMap == nil || len(smResp.SeatMap.Rows) != 18 {
		t.Fatalf("unexpected cached seatmap response: %s", string(raw))
	}

	// 5. PATCH /api/watches/{id}
	newRules := model.SeatRules{MinAdjacent: 4, SkipFrontRows: 3, BestsellerOnly: true}
	newPriority := false
	resp, raw = doReq(t, http.MethodPatch, ts.URL+"/api/watches/"+watchID, tok, model.UpdateWatchRequest{
		Rules:    &newRules,
		Priority: &newPriority,
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PATCH watch status=%d body=%s", resp.StatusCode, string(raw))
	}
	var patchResp model.UpdateWatchResponse
	if err := json.Unmarshal(raw, &patchResp); err != nil {
		t.Fatalf("unmarshal patch: %v", err)
	}
	if patchResp.Watch.Rules != newRules || patchResp.Watch.Priority {
		t.Fatalf("patch did not apply: %+v", patchResp.Watch)
	}

	// PATCH 404
	resp, _ = doReq(t, http.MethodPatch, ts.URL+"/api/watches/w_nonexistent", tok, model.UpdateWatchRequest{Priority: &newPriority})
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("PATCH nonexistent status=%d, want 404", resp.StatusCode)
	}

	// 6. POST /api/movies/{groupKey}/stop-all (deletes watches & tracked_shows)
	resp, raw = doReq(t, http.MethodPost, ts.URL+"/api/movies/"+url.PathEscape(groupKey)+"/stop-all", tok, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("stop-all status=%d body=%s", resp.StatusCode, string(raw))
	}
	var stopResp model.StopAllWatchesResponse
	if err := json.Unmarshal(raw, &stopResp); err != nil || stopResp.StoppedCount != 1 {
		t.Fatalf("stop-all expected StoppedCount=1, got %s", string(raw))
	}

	// Verify watch was deleted by stop-all (repeat DELETE returns 404), then create + DELETE a fresh watch
	resp, _ = doReq(t, http.MethodDelete, ts.URL+"/api/watches/"+watchID, tok, nil)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("DELETE after stop-all status=%d, want 404", resp.StatusCode)
	}

	// 7. Create & DELETE /api/watches/{id}
	resp, raw = doReq(t, http.MethodPost, ts.URL+"/api/watches/bulk", tok, model.BulkCreateWatchesRequest{
		Shows: []model.DiscoveredShowtimeDTO{showDTO},
		Rules: model.SeatRules{MinAdjacent: 2},
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("re-create bulk status=%d", resp.StatusCode)
	}
	_ = json.Unmarshal(raw, &bulkResp)
	sched.WaitIdle()
	watchID2 := bulkResp.Watches[0].ID

	resp, _ = doReq(t, http.MethodDelete, ts.URL+"/api/watches/"+watchID2, tok, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("DELETE watch status=%d, want 200", resp.StatusCode)
	}
	resp, _ = doReq(t, http.MethodDelete, ts.URL+"/api/watches/"+watchID2, tok, nil)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("repeat DELETE watch status=%d, want 404", resp.StatusCode)
	}

	// 8. POST /api/device/token
	resp, _ = doReq(t, http.MethodPost, ts.URL+"/api/device/token", tok, model.DeviceTokenRequest{Token: "fcm_token_xyz"})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("device token status=%d, want 200", resp.StatusCode)
	}
	gotTok, err := st.GetLatestDeviceToken(context.Background())
	if err != nil || gotTok != "fcm_token_xyz" {
		t.Fatalf("GetLatestDeviceToken = %q err=%v", gotTok, err)
	}

	// 9. PUT /api/settings/cookies
	resp, _ = doReq(t, http.MethodPut, ts.URL+"/api/settings/cookies", tok, model.UpdateCookiesRequest{
		Provider: "bms",
		Cookie:   "cf_clearance=abc",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT cookies bms status=%d, want 200", resp.StatusCode)
	}
	if !srv.bmsClient.HasCookieOverride() {
		t.Fatalf("bmsClient should have cookie override applied live")
	}

	resp, _ = doReq(t, http.MethodPut, ts.URL+"/api/settings/cookies", tok, model.UpdateCookiesRequest{
		Provider: "unknown",
		Cookie:   "x=1",
	})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("PUT cookies unknown status=%d, want 400", resp.StatusCode)
	}
}

type apiShowtimePoller struct {
	mu    sync.Mutex
	shows []model.DiscoveredShowtimeDTO
}

func (p *apiShowtimePoller) PollShowtimes(_ context.Context, _ *model.ShowtimeWatch) ([]model.DiscoveredShowtimeDTO, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make([]model.DiscoveredShowtimeDTO, len(p.shows))
	copy(out, p.shows)
	return out, nil
}

func TestAPI_ShowtimeWatchLifecycle(t *testing.T) {
	poller := &mockPoller{}
	notifier := &mockNotifier{}
	_, ts, _, sched := newTestEnv(t, "http://127.0.0.1:0", "", poller, notifier)
	const tok = "secret-test-token"

	futureDate := time.Now().In(model.ISTLocation()).AddDate(0, 0, 1).Format("2006-01-02")
	swPoller := &apiShowtimePoller{
		shows: []model.DiscoveredShowtimeDTO{
			{VenueCode: "1041684", VenueName: "AMB Cinemas", SessionID: "S1", ShowDate: futureDate, ShowTimeIST: "04:00 PM", Format: "2D"},
		},
	}
	sched.SetShowtimePoller(swPoller)

	// 1. Create showtime watch (without knownSessionIds -> captures baseline on first check)
	resp, raw := doReq(t, http.MethodPost, ts.URL+"/api/showtime-watches", tok, model.CreateShowtimeWatchRequest{
		Provider:   model.ProviderDistrict,
		MovieTitle: "Bhogi",
		MovieID:    "Sv5grplFiK",
		ContentID:  "196977",
		City:       "Hyderabad",
		CitySlug:   "hyderabad",
		CityID:     12,
		VenueCode:  "1041684",
		VenueName:  "AMB Cinemas",
		ShowDate:   futureDate,
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("POST /api/showtime-watches status=%d body=%s", resp.StatusCode, string(raw))
	}
	var swResp model.ShowtimeWatchResponse
	if err := json.Unmarshal(raw, &swResp); err != nil || swResp.Watch.ID == "" {
		t.Fatalf("invalid create showtime watch resp: %v %s", err, string(raw))
	}
	swID := swResp.Watch.ID
	sched.WaitIdle()

	// 2. GET /api/state includes showtimeWatches
	resp, raw = doReq(t, http.MethodGet, ts.URL+"/api/state", tok, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/state status=%d", resp.StatusCode)
	}
	var stateResp model.StateResponse
	if err := json.Unmarshal(raw, &stateResp); err != nil || len(stateResp.ShowtimeWatches) != 1 {
		t.Fatalf("expected 1 showtimeWatch in state, got %s", string(raw))
	}

	// 3a. First check-now captures baseline [S1] silently (0 alerts)
	resp, raw = doReq(t, http.MethodPost, ts.URL+"/api/showtime-watches/"+swID+"/check-now", tok, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("baseline check-now showtime watch status=%d body=%s", resp.StatusCode, string(raw))
	}
	if err := json.Unmarshal(raw, &swResp); err != nil {
		t.Fatalf("unmarshal showtime baseline check-now: %v", err)
	}
	if swResp.Watch.KnownSessionCount != 1 || len(swResp.Watch.NewShows) != 0 || notifier.NewShowAlertCount() != 0 {
		t.Fatalf("expected baseline [S1] with 0 alerts, got %+v alerts=%d", swResp.Watch, notifier.NewShowAlertCount())
	}

	// 3b. Add new show S2 and call check-now -> sends 1 alert and populates NewShows
	swPoller.mu.Lock()
	swPoller.shows = append(swPoller.shows, model.DiscoveredShowtimeDTO{
		VenueCode: "1041684", VenueName: "AMB Cinemas", SessionID: "S2", ShowDate: futureDate, ShowTimeIST: "07:30 PM", Format: "2D",
	})
	swPoller.mu.Unlock()

	resp, raw = doReq(t, http.MethodPost, ts.URL+"/api/showtime-watches/"+swID+"/check-now", tok, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("check-now showtime watch status=%d body=%s", resp.StatusCode, string(raw))
	}
	if err := json.Unmarshal(raw, &swResp); err != nil {
		t.Fatalf("unmarshal showtime check-now: %v", err)
	}
	if swResp.Watch.KnownSessionCount != 2 || len(swResp.Watch.NewShows) != 1 || notifier.NewShowAlertCount() != 1 {
		t.Fatalf("expected 1 new show & 1 alert, got %+v alerts=%d", swResp.Watch, notifier.NewShowAlertCount())
	}

	// 4. DELETE /api/showtime-watches/{id}
	resp, _ = doReq(t, http.MethodDelete, ts.URL+"/api/showtime-watches/"+swID, tok, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("DELETE showtime watch status=%d, want 200", resp.StatusCode)
	}
	resp, _ = doReq(t, http.MethodDelete, ts.URL+"/api/showtime-watches/"+swID, tok, nil)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("repeat DELETE showtime watch status=%d, want 404", resp.StatusCode)
	}
}
