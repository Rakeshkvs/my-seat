package store

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"myseat/internal/model"
)

func openTestStore(t *testing.T) *Store {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "myseat_test.db")
	s, err := Open(dbPath)
	if err != nil {
		t.Fatalf("Open(%q): %v", dbPath, err)
	}
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Errorf("Close(): %v", err)
		}
	})
	return s
}

func sampleShowDTO(provider, venueCode, sessionID, title, city string) model.DiscoveredShowtimeDTO {
	return model.DiscoveredShowtimeDTO{
		Provider:     provider,
		MovieTitle:   title,
		MovieID:      "ET00506990",
		ContentID:    "MV203295",
		City:         city,
		CitySlug:     strings.ToLower(city),
		CityID:       12,
		RegionCode:   "HYD",
		VenueName:    "AAA Cinemas: Ameerpet",
		VenueCode:    venueCode,
		SessionID:    sessionID,
		ProviderID:   "pid1",
		MovieCode:    "mid1",
		FormatCode:   "fid1",
		EncSessionID: "enc1",
		ShowTimeMs:   1795873800000,
		ShowTimeIST:  "07:20 PM",
		ShowDate:     "2026-11-28",
		DateCode:     "20261128",
		Format:       "2D",
		Language:     "Telugu",
		AreaPrices:   map[string]float64{"0000000003": 295.0},
	}
}

func TestOpenWALAndForeignKeys(t *testing.T) {
	s := openTestStore(t)

	var journalMode string
	if err := s.db.QueryRow(`PRAGMA journal_mode;`).Scan(&journalMode); err != nil {
		t.Fatalf("query journal_mode: %v", err)
	}
	if strings.ToLower(journalMode) != "wal" {
		t.Fatalf("expected WAL journal_mode, got %q", journalMode)
	}

	var fk int
	if err := s.db.QueryRow(`PRAGMA foreign_keys;`).Scan(&fk); err != nil {
		t.Fatalf("query foreign_keys: %v", err)
	}
	if fk != 1 {
		t.Fatalf("expected foreign_keys=1, got %d", fk)
	}
}

func TestDeviceTokenAndCookies(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)

	tok, err := s.GetLatestDeviceToken(ctx)
	if err != nil || tok != "" {
		t.Fatalf("expected empty initial token, got %q err=%v", tok, err)
	}

	if err := s.UpsertDeviceToken(ctx, "fcm-tok-1"); err != nil {
		t.Fatalf("UpsertDeviceToken 1: %v", err)
	}
	if err := s.UpsertDeviceToken(ctx, "fcm-tok-2"); err != nil {
		t.Fatalf("UpsertDeviceToken 2: %v", err)
	}
	tok, err = s.GetLatestDeviceToken(ctx)
	if err != nil || tok != "fcm-tok-2" {
		t.Fatalf("expected fcm-tok-2, got %q err=%v", tok, err)
	}

	cookie, err := s.GetProviderCookie(ctx, model.ProviderBMS)
	if err != nil || cookie != "" {
		t.Fatalf("expected empty initial cookie, got %q err=%v", cookie, err)
	}
	if err := s.SetProviderCookie(ctx, model.ProviderBMS, "__cf_bm=abc"); err != nil {
		t.Fatalf("SetProviderCookie 1: %v", err)
	}
	if err := s.SetProviderCookie(ctx, model.ProviderBMS, "__cf_bm=xyz"); err != nil {
		t.Fatalf("SetProviderCookie 2: %v", err)
	}
	cookie, err = s.GetProviderCookie(ctx, model.ProviderBMS)
	if err != nil || cookie != "__cf_bm=xyz" {
		t.Fatalf("expected __cf_bm=xyz, got %q err=%v", cookie, err)
	}
}

func TestCreateWatchesBulkAndDeduplication(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)

	dto1 := sampleShowDTO(model.ProviderBMS, "ACAS", "40654", "ENE Repeat", "Hyderabad")
	dto2 := sampleShowDTO(model.ProviderDistrict, "1041684", "2323826", "ENE Repeat", "Hyderabad")

	watches, shows, err := s.CreateWatchesBulk(ctx, []model.DiscoveredShowtimeDTO{dto1, dto2}, model.SeatRules{
		MinAdjacent:    2,
		SkipFrontRows:  2,
		BestsellerOnly: false,
	}, true)
	if err != nil {
		t.Fatalf("CreateWatchesBulk: %v", err)
	}
	if len(watches) != 2 || len(shows) != 2 {
		t.Fatalf("expected 2 watches and 2 shows, got %d and %d", len(watches), len(shows))
	}
	for _, w := range watches {
		if !strings.HasPrefix(w.ID, "w_") {
			t.Fatalf("expected w_ prefix on watch ID, got %q", w.ID)
		}
		if w.Status != model.StatusActive || !w.Priority {
			t.Fatalf("unexpected watch state: %+v", w)
		}
	}

	// Pause first watch, record alert state, update show poll state.
	paused := model.StatusPaused
	if _, _, err := s.UpdateWatch(ctx, watches[0].ID, model.UpdateWatchRequest{Status: &paused}); err != nil {
		t.Fatalf("UpdateWatch pause: %v", err)
	}
	if err := s.UpdateWatchAlertState(ctx, watches[0].ID, []string{"GOLD|H|11-12"}); err != nil {
		t.Fatalf("UpdateWatchAlertState: %v", err)
	}

	shows[0].ConsecutiveFailures = 2
	shows[0].LastHttpStatus = 200
	if err := s.UpdateShowPollState(ctx, shows[0]); err != nil {
		t.Fatalf("UpdateShowPollState: %v", err)
	}

	// Re-adding the same show should reuse tracked_show (preserving poll state) & reactivate existing watch with updated rules.
	dto1Updated := dto1
	dto1Updated.AreaPrices = map[string]float64{"0000000003": 310.0, "0000000005": 400.0}
	reWatches, reShows, err := s.CreateWatchesBulk(ctx, []model.DiscoveredShowtimeDTO{dto1Updated}, model.SeatRules{
		MinAdjacent:    3,
		SkipFrontRows:  1,
		BestsellerOnly: true,
	}, false)
	if err != nil {
		t.Fatalf("CreateWatchesBulk dedup: %v", err)
	}
	if len(reWatches) != 1 || reWatches[0].ID != watches[0].ID {
		t.Fatalf("expected reused watch ID %q, got %+v", watches[0].ID, reWatches)
	}
	if reWatches[0].Status != model.StatusActive || reWatches[0].Priority {
		t.Fatalf("expected reactivated non-priority watch, got %+v", reWatches[0])
	}
	if reWatches[0].Rules.MinAdjacent != 3 || reWatches[0].Rules.SkipFrontRows != 1 || !reWatches[0].Rules.BestsellerOnly {
		t.Fatalf("expected updated rules, got %+v", reWatches[0].Rules)
	}
	if len(reWatches[0].LastAlertedBlockKeys) != 0 {
		t.Fatalf("expected cleared alert keys when rules changed, got %v", reWatches[0].LastAlertedBlockKeys)
	}
	if reShows[0].ConsecutiveFailures != 2 || reShows[0].AreaPrices["0000000005"] != 400.0 {
		t.Fatalf("expected preserved poll state + updated area prices, got %+v", reShows[0])
	}

	allWatches, allShows, err := s.ListAllWatchesAndShows(ctx)
	if err != nil {
		t.Fatalf("ListAllWatchesAndShows: %v", err)
	}
	if len(allWatches) != 2 || len(allShows) != 2 {
		t.Fatalf("expected 2 total watches and 2 shows, got %d and %d", len(allWatches), len(allShows))
	}
}

func TestUpdateWatchDeleteOrphanAndStopAll(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)

	dto1 := sampleShowDTO(model.ProviderBMS, "ACAS", "40654", "ENE Repeat", "Hyderabad")
	dto2 := sampleShowDTO(model.ProviderBMS, "AMB", "50001", "ENE Repeat", "Hyderabad")
	dto3 := sampleShowDTO(model.ProviderBMS, "PVR", "60001", "Other Movie", "Hyderabad")

	watches, _, err := s.CreateWatchesBulk(ctx, []model.DiscoveredShowtimeDTO{dto1, dto2, dto3}, model.SeatRules{MinAdjacent: 2}, false)
	if err != nil {
		t.Fatalf("CreateWatchesBulk: %v", err)
	}

	// UpdateWatch rules + priority + invalid status check
	newRules := model.SeatRules{MinAdjacent: 4, SkipFrontRows: 3, BestsellerOnly: true}
	prio := true
	updated, _, err := s.UpdateWatch(ctx, watches[0].ID, model.UpdateWatchRequest{
		Rules:    &newRules,
		Priority: &prio,
	})
	if err != nil {
		t.Fatalf("UpdateWatch: %v", err)
	}
	if updated.Rules != newRules || !updated.Priority {
		t.Fatalf("unexpected updated watch: %+v", updated)
	}

	badStatus := "BOGUS"
	if _, _, err := s.UpdateWatch(ctx, watches[0].ID, model.UpdateWatchRequest{Status: &badStatus}); err == nil {
		t.Fatalf("expected error on invalid status")
	}

	// StopAllByMovieGroup deletes both seat watches AND showtime watches in "ene repeat|hyderabad" and cleans orphaned tracked_shows.
	if _, err := s.CreateShowtimeWatch(ctx, model.CreateShowtimeWatchRequest{
		Provider:   model.ProviderDistrict,
		MovieTitle: "ENE Repeat",
		MovieID:    "M1",
		City:       "Hyderabad",
		VenueCode:  "1041684",
		VenueName:  "AMB",
		ShowDate:   "2026-11-28",
	}); err != nil {
		t.Fatalf("CreateShowtimeWatch ENE: %v", err)
	}
	otherSW, err := s.CreateShowtimeWatch(ctx, model.CreateShowtimeWatchRequest{
		Provider:   model.ProviderDistrict,
		MovieTitle: "Other Movie",
		MovieID:    "M2",
		City:       "Hyderabad",
		VenueCode:  "1041684",
		VenueName:  "AMB",
		ShowDate:   "2026-11-28",
	})
	if err != nil {
		t.Fatalf("CreateShowtimeWatch Other: %v", err)
	}

	stopped, err := s.StopAllByMovieGroup(ctx, "ENE Repeat|Hyderabad")
	if err != nil {
		t.Fatalf("StopAllByMovieGroup: %v", err)
	}
	if stopped != 3 {
		t.Fatalf("expected 3 deleted watches (2 seat + 1 showtime), got %d", stopped)
	}

	if _, _, err := s.GetWatch(ctx, watches[0].ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound for deleted watch[0], got %v", err)
	}
	if _, err := s.GetShow(ctx, watches[0].ShowID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound for orphaned tracked_show[0], got %v", err)
	}

	activeShows, activeByShow, err := s.ListActiveShowsAndWatches(ctx)
	if err != nil {
		t.Fatalf("ListActiveShowsAndWatches: %v", err)
	}
	if len(activeShows) != 1 || len(activeByShow) != 1 {
		t.Fatalf("expected 1 remaining active show, got %d", len(activeShows))
	}
	remSW, err := s.ListShowtimeWatches(ctx)
	if err != nil || len(remSW) != 1 || remSW[0].ID != otherSW.ID {
		t.Fatalf("expected only Other Movie showtime watch remaining, got %+v err=%v", remSW, err)
	}

	// DeleteWatch removes orphan tracked_show on remaining watch[2]
	showID2 := watches[2].ShowID
	if err := s.DeleteWatch(ctx, watches[2].ID); err != nil {
		t.Fatalf("DeleteWatch: %v", err)
	}
	if _, _, err := s.GetWatch(ctx, watches[2].ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound for deleted watch, got %v", err)
	}
	if _, err := s.GetShow(ctx, showID2); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound for orphaned tracked_show, got %v", err)
	}
}

func TestPollStateSeatMapRoundTripAndEndShowWatches(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)

	dto := sampleShowDTO(model.ProviderBMS, "ACAS", "40654", "ENE Repeat", "Hyderabad")
	watches, shows, err := s.CreateWatchesBulk(ctx, []model.DiscoveredShowtimeDTO{dto}, model.SeatRules{MinAdjacent: 2}, false)
	if err != nil {
		t.Fatalf("CreateWatchesBulk: %v", err)
	}

	sh := shows[0]
	sh.ConsecutiveFailures = 4
	sh.FailureAlertSent = true
	sh.LastCheckedMs = 1795869000000
	sh.LastHttpStatus = 200
	sh.LastError = "transient"
	sh.NextPollMs = 1795869015000
	sh.CachedSeatMap = &model.NormalizedSeatMap{
		MaxColumns:         24,
		HasUnknownStatuses: true,
		UnknownStatusCodes: []string{"5"},
		FetchedAtMs:        1795869000000,
		Rows: []model.SeatRow{
			{
				AreaLabel:      "GOLD",
				RowLabel:       "H",
				ScreenRowIndex: 6,
				AisleGapAfter:  true,
				Price:          295.0,
				Cells: []model.SeatCell{
					{ColumnIndex: 11, DisplayNumber: "11", State: model.SeatFree, IsBestseller: true},
					{ColumnIndex: 12, DisplayNumber: "12", State: model.SeatFree, IsBestseller: false},
				},
			},
		},
	}

	if err := s.UpdateShowPollState(ctx, sh); err != nil {
		t.Fatalf("UpdateShowPollState: %v", err)
	}

	gotShow, err := s.GetShow(ctx, sh.ShowID)
	if err != nil {
		t.Fatalf("GetShow: %v", err)
	}
	if !gotShow.FailureAlertSent || gotShow.ConsecutiveFailures != 4 || gotShow.NextPollMs != 1795869015000 {
		t.Fatalf("poll state mismatch: %+v", gotShow)
	}
	if gotShow.CachedSeatMap == nil || len(gotShow.CachedSeatMap.Rows) != 1 {
		t.Fatalf("cached seat map missing: %+v", gotShow.CachedSeatMap)
	}
	if gotShow.CachedSeatMap.Rows[0].Cells[0].DisplayNumber != "11" || !gotShow.CachedSeatMap.HasUnknownStatuses {
		t.Fatalf("cached seat map content mismatch: %+v", gotShow.CachedSeatMap)
	}

	if err := s.UpdateWatchAlertState(ctx, watches[0].ID, []string{"GOLD|H|11-12"}); err != nil {
		t.Fatalf("UpdateWatchAlertState: %v", err)
	}
	gotWatch, _, err := s.GetWatch(ctx, watches[0].ID)
	if err != nil {
		t.Fatalf("GetWatch: %v", err)
	}
	if len(gotWatch.LastAlertedBlockKeys) != 1 || gotWatch.LastAlertedBlockKeys[0] != "GOLD|H|11-12" {
		t.Fatalf("expected saved alert key, got %v", gotWatch.LastAlertedBlockKeys)
	}

	if err := s.EndShowWatches(ctx, sh.ShowID); err != nil {
		t.Fatalf("EndShowWatches: %v", err)
	}
	forShow, err := s.GetWatchesForShow(ctx, sh.ShowID)
	if err != nil {
		t.Fatalf("GetWatchesForShow: %v", err)
	}
	if len(forShow) != 1 || forShow[0].Status != model.StatusEnded {
		t.Fatalf("expected ENDED watch, got %+v", forShow)
	}
}

func TestMigrateExistingDBUpgradesCleanly(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "legacy.db")
	rawDB, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("open legacy db: %v", err)
	}
	legacySchema := `
CREATE TABLE tracked_shows (
	show_id TEXT PRIMARY KEY,
	provider TEXT NOT NULL,
	movie_title TEXT NOT NULL,
	movie_id TEXT NOT NULL DEFAULT '',
	content_id TEXT NOT NULL DEFAULT '',
	city TEXT NOT NULL DEFAULT '',
	city_slug TEXT NOT NULL DEFAULT '',
	city_id INTEGER NOT NULL DEFAULT 0,
	region_code TEXT NOT NULL DEFAULT '',
	venue_name TEXT NOT NULL DEFAULT '',
	venue_code TEXT NOT NULL DEFAULT '',
	session_id TEXT NOT NULL DEFAULT '',
	provider_id TEXT NOT NULL DEFAULT '',
	movie_code TEXT NOT NULL DEFAULT '',
	format_code TEXT NOT NULL DEFAULT '',
	enc_session_id TEXT NOT NULL DEFAULT '',
	show_time_ms INTEGER NOT NULL DEFAULT 0,
	show_date TEXT NOT NULL DEFAULT '',
	date_code TEXT NOT NULL DEFAULT '',
	format TEXT NOT NULL DEFAULT '',
	language TEXT NOT NULL DEFAULT '',
	area_prices_json TEXT NOT NULL DEFAULT '{}',
	consecutive_failures INTEGER NOT NULL DEFAULT 0,
	failure_alert_sent INTEGER NOT NULL DEFAULT 0,
	last_checked_ms INTEGER NOT NULL DEFAULT 0,
	last_http_status INTEGER NOT NULL DEFAULT 0,
	last_error TEXT NOT NULL DEFAULT '',
	next_poll_ms INTEGER NOT NULL DEFAULT 0,
	cached_seat_map_json TEXT NOT NULL DEFAULT ''
);
CREATE TABLE watches (
	id TEXT PRIMARY KEY,
	show_id TEXT NOT NULL,
	movie_group_key TEXT NOT NULL,
	min_adjacent INTEGER NOT NULL DEFAULT 1,
	skip_front_rows INTEGER NOT NULL DEFAULT 0,
	bestseller_only INTEGER NOT NULL DEFAULT 0,
	status TEXT NOT NULL DEFAULT 'ACTIVE',
	priority INTEGER NOT NULL DEFAULT 0,
	last_alerted_keys_json TEXT NOT NULL DEFAULT '[]',
	created_at_ms INTEGER NOT NULL DEFAULT 0,
	updated_at_ms INTEGER NOT NULL DEFAULT 0
);
INSERT INTO tracked_shows (show_id, provider, movie_title) VALUES ('bms:ACAS:1', 'bms', 'Legacy Movie');
INSERT INTO watches (id, show_id, movie_group_key) VALUES ('w_legacy', 'bms:ACAS:1', 'legacy movie|');
`
	if _, err := rawDB.Exec(legacySchema); err != nil {
		t.Fatalf("exec legacy schema: %v", err)
	}
	_ = rawDB.Close()

	// Reopening with store.Open must idempotently migrate watches + create showtime_watches with zero errors.
	s, err := Open(dbPath)
	if err != nil {
		t.Fatalf("Open legacy db failed: %v", err)
	}
	defer s.Close()

	w, _, err := s.GetWatch(context.Background(), "w_legacy")
	if err != nil {
		t.Fatalf("GetWatch legacy: %v", err)
	}
	if w.BaselineCaptured || w.KnownFreeSeatKeys == nil || len(w.KnownFreeSeatKeys) != 0 || w.NotifiedSeatKeys == nil {
		t.Fatalf("unexpected migrated watch defaults: %+v", w)
	}
}

func TestUpdateWatchPreservesBaselineAndBulkReactivationResetsBaseline(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)

	dto := sampleShowDTO(model.ProviderDistrict, "1041684", "2323826", "ENE Repeat", "Hyderabad")
	watches, _, err := s.CreateWatchesBulk(ctx, []model.DiscoveredShowtimeDTO{dto}, model.SeatRules{MinAdjacent: 2}, false)
	if err != nil {
		t.Fatalf("CreateWatchesBulk: %v", err)
	}
	wID := watches[0].ID

	if err := s.UpdateWatchTrackingState(ctx, wID, true, []string{"GOLD|H|11", "GOLD|H|12"}, []string{"GOLD|H|12"}, []string{"GOLD|H|11-12"}); err != nil {
		t.Fatalf("UpdateWatchTrackingState: %v", err)
	}

	// UpdateWatch changing rules MUST keep BaselineCaptured, KnownFreeSeatKeys, NotifiedSeatKeys intact!
	newRules := model.SeatRules{MinAdjacent: 1, SkipFrontRows: 0, BestsellerOnly: false}
	updated, _, err := s.UpdateWatch(ctx, wID, model.UpdateWatchRequest{Rules: &newRules})
	if err != nil {
		t.Fatalf("UpdateWatch: %v", err)
	}
	if !updated.BaselineCaptured || !slices.Equal(updated.KnownFreeSeatKeys, []string{"GOLD|H|11", "GOLD|H|12"}) || !slices.Equal(updated.NotifiedSeatKeys, []string{"GOLD|H|12"}) {
		t.Fatalf("UpdateWatch clobbered baseline/notified state: %+v", updated)
	}

	// End watch, then reactivate via CreateWatchesBulk -> MUST reset baseline!
	if err := s.EndShowWatches(ctx, watches[0].ShowID); err != nil {
		t.Fatalf("EndShowWatches: %v", err)
	}
	reWatches, _, err := s.CreateWatchesBulk(ctx, []model.DiscoveredShowtimeDTO{dto}, model.SeatRules{MinAdjacent: 2}, false)
	if err != nil {
		t.Fatalf("CreateWatchesBulk reactivate: %v", err)
	}
	if reWatches[0].ID != wID || reWatches[0].Status != model.StatusActive {
		t.Fatalf("expected reactivated watch %s, got %+v", wID, reWatches[0])
	}
	if reWatches[0].BaselineCaptured || len(reWatches[0].KnownFreeSeatKeys) != 0 || len(reWatches[0].NotifiedSeatKeys) != 0 {
		t.Fatalf("expected reset baseline on reactivation, got %+v", reWatches[0])
	}
}

func TestShowtimeWatchesCRUDAndDeduplication(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)

	// 1. Create with empty KnownSessionIDs -> BaselineCaptured = false
	sw1, err := s.CreateShowtimeWatch(ctx, model.CreateShowtimeWatchRequest{
		Provider:   model.ProviderDistrict,
		MovieTitle: "Bhogi",
		MovieID:    "Sv5grplFiK",
		ContentID:  "196977",
		City:       "Hyderabad",
		CitySlug:   "hyderabad",
		CityID:     12,
		VenueCode:  "1041684",
		VenueName:  "AMB Cinemas",
		ShowDate:   "2026-11-28",
	})
	if err != nil {
		t.Fatalf("CreateShowtimeWatch: %v", err)
	}
	if !strings.HasPrefix(sw1.ID, "sw_") || sw1.BaselineCaptured || len(sw1.KnownSessionIDs) != 0 || sw1.NewShows == nil {
		t.Fatalf("unexpected created showtime watch: %+v", sw1)
	}

	// 2. Deduplicate same (provider, movie_id, venue_code, show_date) with KnownSessionIDs -> BaselineCaptured = true
	sw2, err := s.CreateShowtimeWatch(ctx, model.CreateShowtimeWatchRequest{
		Provider:        model.ProviderDistrict,
		MovieTitle:      "Bhogi",
		MovieID:         "Sv5grplFiK",
		City:            "Hyderabad",
		VenueCode:       "1041684",
		ShowDate:        "2026-11-28",
		KnownSessionIDs: []string{"S1", "S2", "S1"},
	})
	if err != nil {
		t.Fatalf("CreateShowtimeWatch dedup: %v", err)
	}
	if sw2.ID != sw1.ID || !sw2.BaselineCaptured || !slices.Equal(sw2.KnownSessionIDs, []string{"S1", "S2"}) {
		t.Fatalf("unexpected deduped showtime watch: %+v", sw2)
	}

	// 3. Update state & list
	sw2.NewShows = []string{"07:30 PM · 2D"}
	sw2.LastCheckedMs = 12345
	if err := s.UpdateShowtimeWatchState(ctx, sw2); err != nil {
		t.Fatalf("UpdateShowtimeWatchState: %v", err)
	}
	all, err := s.ListShowtimeWatches(ctx)
	if err != nil || len(all) != 1 || !slices.Equal(all[0].NewShows, []string{"07:30 PM · 2D"}) {
		t.Fatalf("ListShowtimeWatches = %+v err=%v", all, err)
	}

	active, err := s.ListActiveShowtimeWatches(ctx)
	if err != nil || len(active) != 1 {
		t.Fatalf("ListActiveShowtimeWatches = %+v err=%v", active, err)
	}

	// 4. Delete
	if err := s.DeleteShowtimeWatch(ctx, sw1.ID); err != nil {
		t.Fatalf("DeleteShowtimeWatch: %v", err)
	}
	if err := s.DeleteShowtimeWatch(ctx, sw1.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound on repeat delete, got %v", err)
	}
}
