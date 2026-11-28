package district

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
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

func TestParseSeatLayout_RealFixture(t *testing.T) {
	raw := readFixture(t, "district_seatlayout_1041684_2323826.json")
	prices := map[string]float64{
		"2137": 225,
		"2138": 150,
		"2139": 225,
		"2140": 100,
		"2141": 50,
	}

	sm, err := ParseSeatLayout(raw, prices, 1795869000000)
	if err != nil {
		t.Fatalf("ParseSeatLayout failed: %v", err)
	}

	if len(sm.Rows) != 25 {
		t.Fatalf("expected 25 real rows, got %d", len(sm.Rows))
	}
	if sm.HasUnknownStatuses || len(sm.UnknownStatusCodes) != 0 {
		t.Fatalf("expected 0 unknown statuses, got %v %v", sm.HasUnknownStatuses, sm.UnknownStatusCodes)
	}

	var foundLowerE, foundReclinerRC, foundBalconyH, foundBalconyG bool
	freeCount, soldCount, bestCount, reclinerFree := 0, 0, 0, 0

	for _, r := range sm.Rows {
		if r.AreaLabel == "LOWER CLASS" && r.RowLabel == "E" {
			foundLowerE = true
			if r.ScreenRowIndex != 0 {
				t.Errorf("LOWER CLASS E ScreenRowIndex = %d, want 0", r.ScreenRowIndex)
			}
			if r.Price != 50 {
				t.Errorf("LOWER CLASS E Price = %v, want 50", r.Price)
			}
		}
		if r.AreaLabel == "RECLINER" && r.RowLabel == "RC" {
			foundReclinerRC = true
			if r.ScreenRowIndex != 24 {
				t.Errorf("RECLINER RC ScreenRowIndex = %d, want 24", r.ScreenRowIndex)
			}
			if r.Price != 225 {
				t.Errorf("RECLINER RC Price = %v, want 225", r.Price)
			}
			for _, c := range r.Cells {
				if c.State == model.SeatFree {
					reclinerFree++
				}
			}
		}
		if r.AreaLabel == "BALCONY" && r.RowLabel == "H" {
			foundBalconyH = true
			if !r.AisleGapAfter {
				t.Errorf("BALCONY H AisleGapAfter = false, want true (GridRowId 27521 -> 27523)")
			}
		}
		if r.AreaLabel == "BALCONY" && r.RowLabel == "G" {
			foundBalconyG = true
			if r.AisleGapAfter {
				t.Errorf("BALCONY G AisleGapAfter = true, want false")
			}
		}

		for _, c := range r.Cells {
			switch c.State {
			case model.SeatFree:
				freeCount++
			case model.SeatSold:
				soldCount++
			}
			if c.IsBestseller {
				bestCount++
			}
		}
	}

	if !foundLowerE || !foundReclinerRC || !foundBalconyH || !foundBalconyG {
		t.Fatalf("missing expected rows: lowerE=%v reclinerRC=%v balconyH=%v balconyG=%v", foundLowerE, foundReclinerRC, foundBalconyH, foundBalconyG)
	}
	if freeCount != 416 {
		t.Errorf("freeCount = %d, want 416", freeCount)
	}
	if reclinerFree != 5 {
		t.Errorf("reclinerFree = %d, want 5", reclinerFree)
	}
	if soldCount != 397 {
		t.Errorf("soldCount = %d, want 397", soldCount)
	}
	if bestCount != 51 {
		t.Errorf("bestCount = %d, want 51", bestCount)
	}
}

func TestParseSeatLayout_SyntheticEdgeCases(t *testing.T) {
	t.Run("couple_seats_and_statuses_and_blank_row", func(t *testing.T) {
		payload := `{
			"freeSeating": false,
			"seatLayout": {
				"colAreas": {
					"objArea": [
						{
							"AreaDesc": "GOLD",
							"AreaCode": "G1",
							"AreaNum": 2,
							"objRow": [
								{
									"GridRowId": "10",
									"PhyRowId": "A",
									"objSeat": [
										{"GridSeatNum": 3, "SeatStatus": "0", "displaySeatNumber": "3", "groupedPosition": "1"},
										{"GridSeatNum": 1, "SeatStatus": "1", "displaySeatNumber": "1", "groupedPosition": "1"},
										{"GridSeatNum": 5, "SeatStatus": "1000", "displaySeatNumber": "5"},
										{"GridSeatNum": 6, "SeatStatus": "999", "displaySeatNumber": "6"}
									]
								},
								{
									"GridRowId": "11",
									"PhyRowId": "",
									"objSeat": []
								},
								{
									"GridRowId": "12",
									"PhyRowId": "B",
									"objSeat": [
										{"GridSeatNum": 1, "SeatStatus": "0", "displaySeatNumber": "1", "groupedPosition": 2, "highlightSeat": "bestSeat"},
										{"GridSeatNum": 2, "SeatStatus": "0", "displaySeatNumber": "2", "groupedPosition": 2}
									]
								}
							]
						}
					]
				}
			}
		}`

		sm, err := ParseSeatLayout([]byte(payload), map[string]float64{"GOLD": 300}, 1000)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(sm.Rows) != 2 {
			t.Fatalf("expected 2 real rows (blank skipped), got %d", len(sm.Rows))
		}
		if !sm.Rows[0].AisleGapAfter {
			t.Errorf("expected AisleGapAfter on row A due to blank row / GridRowId jump")
		}
		if sm.Rows[0].ScreenRowIndex != 1 || sm.Rows[1].ScreenRowIndex != 0 {
			t.Errorf("unexpected screenRowIndexes: %d, %d", sm.Rows[0].ScreenRowIndex, sm.Rows[1].ScreenRowIndex)
		}
		if sm.Rows[0].Price != 300 {
			t.Errorf("expected area price fallback by label 300, got %v", sm.Rows[0].Price)
		}
		// Cells sorted by GridSeatNum: 1, 3, 5, 6
		cellsA := sm.Rows[0].Cells
		if cellsA[0].ColumnIndex != 1 || cellsA[1].ColumnIndex != 3 {
			t.Fatalf("cells not sorted by GridSeatNum: %+v", cellsA)
		}
		if cellsA[1].State != model.SeatSold {
			t.Errorf("couple seat partner (GridSeatNum 3) should propagate SOLD, got %s", cellsA[1].State)
		}
		if cellsA[2].State != model.SeatUnavailable {
			t.Errorf("SeatStatus 1000 should map to UNAVAILABLE, got %s", cellsA[2].State)
		}
		if cellsA[3].State != model.SeatUnavailable {
			t.Errorf("SeatStatus 999 should map to UNAVAILABLE, got %s", cellsA[3].State)
		}
		if !sm.HasUnknownStatuses || len(sm.UnknownStatusCodes) != 1 || sm.UnknownStatusCodes[0] != "999" {
			t.Errorf("unexpected unknown statuses: %v %v", sm.HasUnknownStatuses, sm.UnknownStatusCodes)
		}
		// Row B: both couple seats free -> stay FREE
		for _, c := range sm.Rows[1].Cells {
			if c.State != model.SeatFree {
				t.Errorf("row B free couple seat became %s", c.State)
			}
		}
		if !sm.Rows[1].Cells[0].IsBestseller {
			t.Errorf("expected bestseller true on row B seat 1")
		}
	})

	t.Run("free_seating_error", func(t *testing.T) {
		_, err := ParseSeatLayout([]byte(`{"freeSeating": true}`), nil, 0)
		if err == nil {
			t.Fatal("expected error for freeSeating: true")
		}
	})

	t.Run("empty_areas_error", func(t *testing.T) {
		_, err := ParseSeatLayout([]byte(`{"freeSeating": false, "seatLayout":{"colAreas":{"objArea":[]}}}`), nil, 0)
		if err == nil {
			t.Fatal("expected error for empty objArea")
		}
	})

	t.Run("stringified_numeric_fields_and_heterogeneous_providers", func(t *testing.T) {
		payload := `{
			"freeSeating": false,
			"mCode": 0,
			"seatLayout": {
				"colAreas": {
					"intMinSeatId": "1",
					"intMaxSeatId": "12",
					"Count": "2",
					"objArea": [
						{
							"AreaDesc": "RECLINER",
							"AreaCode": 2101,
							"AreaNum": "5",
							"objRow": [
								{
									"GridRowId": 100,
									"PhyRowId": "R",
									"objSeat": [
										{"GridSeatNum": "12", "SeatStatus": 0, "seatNumber": "12", "displaySeatNumber": 12},
										{"GridSeatNum": "11", "SeatStatus": "1", "seatNumber": "11", "displaySeatNumber": "11"}
									]
								}
							]
						},
						{
							"AreaDesc": "GOLD",
							"AreaCode": "2102",
							"AreaNum": "2.0",
							"objRow": [
								{
									"GridRowId": "90",
									"PhyRowId": "A",
									"objSeat": [
										{"GridSeatNum": "1", "SeatStatus": 0, "seatNumber": 1, "displaySeatNumber": ""},
										{"GridSeatNum": "", "SeatStatus": null, "seatNumber": null, "displaySeatNumber": null}
									]
								}
							]
						}
					]
				}
			}
		}`

		sm, err := ParseSeatLayout([]byte(payload), map[string]float64{"2101": 450, "GOLD": 250}, 1234)
		if err != nil {
			t.Fatalf("ParseSeatLayout failed on stringified numeric fields: %v", err)
		}
		if len(sm.Rows) != 2 {
			t.Fatalf("expected 2 rows, got %d", len(sm.Rows))
		}
		// AreaNum "5" sorts before AreaNum "2.0"
		if sm.Rows[0].AreaLabel != "RECLINER" || sm.Rows[0].Price != 450 {
			t.Fatalf("unexpected first row (AreaNum=5): %+v", sm.Rows[0])
		}
		if sm.Rows[0].Cells[0].ColumnIndex != 11 || sm.Rows[0].Cells[1].ColumnIndex != 12 {
			t.Fatalf("unexpected GridSeatNum ordering: %+v", sm.Rows[0].Cells)
		}
		if sm.Rows[0].Cells[1].DisplayNumber != "12" || sm.Rows[0].Cells[1].State != model.SeatFree {
			t.Fatalf("unexpected seat 12: %+v", sm.Rows[0].Cells[1])
		}
		if sm.MaxColumns != 12 {
			t.Errorf("MaxColumns = %d, want 12", sm.MaxColumns)
		}
		if sm.Rows[1].AreaLabel != "GOLD" || sm.Rows[1].Price != 250 {
			t.Fatalf("unexpected second row (AreaNum=2.0): %+v", sm.Rows[1])
		}
		if sm.Rows[1].Cells[1].DisplayNumber != "1" {
			t.Errorf("expected DisplayNumber fallback to SeatNumber \"1\", got %q", sm.Rows[1].Cells[1].DisplayNumber)
		}
	})

	t.Run("ascending_area_num_preserves_back_of_hall_first_order", func(t *testing.T) {
		payload := `{
			"freeSeating": false,
			"seatLayout": {
				"colAreas": {
					"objArea": [
						{
							"AreaDesc": "RECLINER",
							"AreaCode": "1",
							"AreaNum": "1",
							"objRow": [
								{
									"GridRowId": "1",
									"PhyRowId": "A",
									"objSeat": [
										{"GridSeatNum": 1, "SeatStatus": "0", "displaySeatNumber": "1"}
									]
								}
							]
						},
						{
							"AreaDesc": "PRIME",
							"AreaCode": "2",
							"AreaNum": "2",
							"objRow": [
								{
									"GridRowId": "2",
									"PhyRowId": "B",
									"objSeat": [
										{"GridSeatNum": 1, "SeatStatus": "0", "displaySeatNumber": "1"}
									]
								}
							]
						},
						{
							"AreaDesc": "CLASSIC",
							"AreaCode": "4",
							"AreaNum": "4",
							"objRow": [
								{
									"GridRowId": "3",
									"PhyRowId": "K",
									"objSeat": [
										{"GridSeatNum": 1, "SeatStatus": "0", "displaySeatNumber": "1"}
									]
								}
							]
						}
					]
				}
			}
		}`

		sm, err := ParseSeatLayout([]byte(payload), map[string]float64{"1": 350, "2": 250, "4": 150}, 1000)
		if err != nil {
			t.Fatalf("ParseSeatLayout failed: %v", err)
		}
		if len(sm.Rows) != 3 {
			t.Fatalf("expected 3 rows, got %d", len(sm.Rows))
		}
		if sm.Rows[0].AreaLabel != "RECLINER" || sm.Rows[0].RowLabel != "A" || sm.Rows[0].ScreenRowIndex != 2 {
			t.Errorf("row 0 = %+v, want RECLINER A ScreenRowIndex=2 (back of hall)", sm.Rows[0])
		}
		if sm.Rows[1].AreaLabel != "PRIME" || sm.Rows[1].RowLabel != "B" || sm.Rows[1].ScreenRowIndex != 1 {
			t.Errorf("row 1 = %+v, want PRIME B ScreenRowIndex=1", sm.Rows[1])
		}
		if sm.Rows[2].AreaLabel != "CLASSIC" || sm.Rows[2].RowLabel != "K" || sm.Rows[2].ScreenRowIndex != 0 {
			t.Errorf("row 2 = %+v, want CLASSIC K ScreenRowIndex=0 (front of hall, skipped by skipFrontRows)", sm.Rows[2])
		}
	})

	t.Run("seat_status_3_empty_phy_row_and_duplicate_phy_row", func(t *testing.T) {
		payload := `{
			"freeSeating": false,
			"seatLayout": {
				"colAreas": {
					"objArea": [
						{
							"AreaDesc": "BALCONY",
							"AreaCode": "B1",
							"AreaNum": "1",
							"objRow": [
								{
									"GridRowId": "1",
									"PhyRowId": "",
									"objSeat": [
										{"GridSeatNum": 1, "SeatStatus": "3", "seatNumber": "1", "displaySeatNumber": "1"},
										{"GridSeatNum": 2, "SeatStatus": "0", "seatNumber": "2", "displaySeatNumber": "2"}
									]
								},
								{
									"GridRowId": "2",
									"PhyRowId": "",
									"objSeat": [
										{"GridSeatNum": 1, "SeatStatus": "3", "seatNumber": "2", "displaySeatNumber": "B2"}
									]
								},
								{
									"GridRowId": "3",
									"PhyRowId": "SC-D",
									"objSeat": [
										{"GridSeatNum": 1, "SeatStatus": "0", "seatNumber": "1", "displaySeatNumber": "1"}
									]
								},
								{
									"GridRowId": "4",
									"PhyRowId": "SC-D",
									"objSeat": [
										{"GridSeatNum": 1, "SeatStatus": "0", "seatNumber": "1", "displaySeatNumber": "1"}
									]
								},
								{
									"GridRowId": "5",
									"PhyRowId": "SC-D",
									"objSeat": [
										{"GridSeatNum": 1, "SeatStatus": "0", "seatNumber": "1", "displaySeatNumber": "1"}
									]
								}
							]
						}
					]
				}
			}
		}`

		sm, err := ParseSeatLayout([]byte(payload), nil, 1000)
		if err != nil {
			t.Fatalf("ParseSeatLayout failed: %v", err)
		}
		if sm.HasUnknownStatuses || sm.UnknownStatusCodes == nil || len(sm.UnknownStatusCodes) != 0 {
			t.Fatalf("expected SeatStatus 3 to be known SOLD with non-nil empty UnknownStatusCodes, got hasUnknown=%v codes=%#v", sm.HasUnknownStatuses, sm.UnknownStatusCodes)
		}
		if len(sm.Rows) != 5 {
			t.Fatalf("expected 5 rows, got %d", len(sm.Rows))
		}
		if sm.Rows[0].Cells[0].State != model.SeatSold {
			t.Errorf("SeatStatus 3 mapped to %s, want SOLD", sm.Rows[0].Cells[0].State)
		}
		if sm.Rows[0].RowLabel != "R1" {
			t.Errorf("numeric-only empty PhyRowId = %q, want R1", sm.Rows[0].RowLabel)
		}
		if sm.Rows[1].RowLabel != "B" {
			t.Errorf("inferred empty PhyRowId from B2/2 = %q, want B", sm.Rows[1].RowLabel)
		}
		if sm.Rows[2].RowLabel != "SC-D" || sm.Rows[3].RowLabel != "SC-D#2" || sm.Rows[4].RowLabel != "SC-D#3" {
			t.Errorf("duplicate PhyRowId labels = [%q, %q, %q], want [SC-D, SC-D#2, SC-D#3]",
				sm.Rows[2].RowLabel, sm.Rows[3].RowLabel, sm.Rows[4].RowLabel)
		}
	})
}

func TestParseCities_RealFixture(t *testing.T) {
	raw := readFixture(t, "district_v3_cities.json")
	cities, err := ParseCities(raw)
	if err != nil {
		t.Fatalf("ParseCities failed: %v", err)
	}
	if len(cities) == 0 {
		t.Fatal("expected cities")
	}
	// topCities starts with [1, 4, 34, 9 (absent), 12, 13, ...], so Hyderabad (12) is at index 3.
	if cities[0].ID != 1 || cities[3].ID != 12 {
		t.Fatalf("topCities not ordered first: got index0=%d index3=%d", cities[0].ID, cities[3].ID)
	}
	if cities[3].Name != "Hyderabad" || cities[3].Slug != "hyderabad" {
		t.Fatalf("expected Hyderabad at index 3, got %+v", cities[3])
	}
}

func TestParseMovies_RealFixture(t *testing.T) {
	raw := readFixture(t, "district_v3_movies_hyderabad.json")
	movies, err := ParseMovies(raw)
	if err != nil {
		t.Fatalf("ParseMovies failed: %v", err)
	}
	if len(movies) != 27 {
		t.Fatalf("expected 27 deduplicated movies, got %d", len(movies))
	}
	seenIDs := make(map[string]bool, len(movies))
	var foundBhogi, foundRamayana bool
	for _, m := range movies {
		if seenIDs[m.MovieID] {
			t.Fatalf("duplicate MovieID %q in ParseMovies output", m.MovieID)
		}
		seenIDs[m.MovieID] = true
		if m.Title == "Bhogi" {
			foundBhogi = true
			if m.MovieID != "Sv5grplFiK" || m.ContentID != "196977" {
				t.Errorf("Bhogi mismatch: %+v", m)
			}
		}
		if m.MovieID == "5kHJz93Zh0" {
			foundRamayana = true
			if m.Title != "Ramayana" || m.Format != "3D, 2D" {
				t.Errorf("Ramayana Telugu format merge mismatch: %+v", m)
			}
		}
	}
	if !foundBhogi || !foundRamayana {
		t.Fatalf("missing expected movies: bhogi=%v ramayana=%v", foundBhogi, foundRamayana)
	}
}

func TestParseCinemas_RealFixture(t *testing.T) {
	raw := readFixture(t, "district_v3_cinemas_hyderabad.json")
	cinemas, err := ParseCinemas(raw)
	if err != nil {
		t.Fatalf("ParseCinemas failed: %v", err)
	}
	if len(cinemas) != 55 {
		t.Fatalf("expected 55 Hyderabad cinemas, got %d", len(cinemas))
	}
	var foundMovieMax, foundCinepolis bool
	for _, c := range cinemas {
		if c.ID == "" || c.Name == "" || c.Address == "" {
			t.Fatalf("cinema missing required field: %+v", c)
		}
		if c.ID == "52274" && c.Name == "MovieMax AMR ECIL, Secunderabad, Hyderabad" {
			foundMovieMax = true
		}
		if c.ID == "1977" && c.Name == "Cinepolis Mantra Mall, Upparpally, Hyderabad" {
			foundCinepolis = true
		}
	}
	if !foundMovieMax || !foundCinepolis {
		t.Fatalf("missing expected cinemas: movieMax=%v cinepolis=%v", foundMovieMax, foundCinepolis)
	}
}

func TestDedupSessionDates(t *testing.T) {
	v3Raw := []byte(`{
		"meta": {"movies": [{"id": "M1", "frmtId": "F1", "name": "Test"}], "cinemas": []},
		"data": {"sessionDates": ["2026-11-28", "2026-11-28", "2026-11-29"]},
		"pageData": {"sessions": {}}
	}`)
	_, v3Dates, _, err := ParseShowtimesV3(v3Raw, "Hyderabad", "hyderabad", 12)
	if err != nil || len(v3Dates) != 2 || v3Dates[0] != "2026-11-28" || v3Dates[1] != "2026-11-29" {
		t.Fatalf("ParseShowtimesV3 dates = %v err=%v", v3Dates, err)
	}

	ssrRaw := []byte(`{
		"meta": {"movie": {"name": "Test"}},
		"data": {"sessionDates": ["2026-11-28", "2026-11-28", "2026-11-29"]},
		"pageData": {"nearbyCinemas": [], "farCinemas": []}
	}`)
	_, ssrDates, _, err := ParseMovieSSR(ssrRaw, "Hyderabad", "hyderabad", 12)
	if err != nil || len(ssrDates) != 2 || ssrDates[0] != "2026-11-28" || ssrDates[1] != "2026-11-29" {
		t.Fatalf("ParseMovieSSR dates = %v err=%v", ssrDates, err)
	}

	cinemaRaw := []byte(`{
		"props": {"pageProps": {"data": {
			"cinemaId": "1101585",
			"cinemaName": "Test Cinema",
			"serverState": {"1101585": {
				"data": {"sessionDates": ["2026-11-28", "2026-11-28", "2026-11-29"]},
				"arrangedSessions": []
			}}
		}}}
	}`)
	_, cinemaDates, _, err := ParseCinemaSSR(cinemaRaw, "Hyderabad", "hyderabad", 12)
	if err != nil || len(cinemaDates) != 2 || cinemaDates[0] != "2026-11-28" || cinemaDates[1] != "2026-11-29" {
		t.Fatalf("ParseCinemaSSR dates = %v err=%v", cinemaDates, err)
	}
}

func TestParseShowtimesV3_RealFixture(t *testing.T) {
	raw := readFixture(t, "district_v3_movie_showtimes.json")
	title, dates, showtimes, err := ParseShowtimesV3(raw, "Hyderabad", "hyderabad", 12)
	if err != nil {
		t.Fatalf("ParseShowtimesV3 failed: %v", err)
	}
	if title != "Bhogi" {
		t.Errorf("title = %q, want Bhogi", title)
	}
	if len(dates) != 6 {
		t.Errorf("dates len = %d, want 6", len(dates))
	}
	if len(showtimes) != 52 {
		t.Fatalf("showtimes len = %d, want 52", len(showtimes))
	}

	cinemas := make(map[string]bool)
	for _, s := range showtimes {
		cinemas[s.VenueCode] = true
		if s.EncSessionID == "" {
			t.Errorf("session %s has empty synthesized EncSessionID", s.SessionID)
		}
	}
	if len(cinemas) != 34 {
		t.Errorf("cinemas count = %d, want 34", len(cinemas))
	}

	var found1101585 bool
	for _, s := range showtimes {
		if s.VenueCode == "1101585" && s.SessionID == "35431__1795869000__156__2324143" {
			found1101585 = true
			if s.ShowTimeIST != "06:00 PM" {
				t.Errorf("1101585 ShowTimeIST = %q, want 06:00 PM (12:30 UTC -> 18:00 IST)", s.ShowTimeIST)
			}
			if s.ShowDate != "2026-11-28" || s.DateCode != "20261128" {
				t.Errorf("1101585 ShowDate/DateCode = %s/%s", s.ShowDate, s.DateCode)
			}
			if len(s.AreaPrices) == 0 || s.AreaPrices["268"] != 150 || s.AreaPrices["269"] != 50 {
				t.Errorf("AreaPrices not populated as expected (incl. sAvail==0): %+v", s.AreaPrices)
			}
		}
	}
	if !found1101585 {
		t.Fatal("cinema 1101585 session not found")
	}
	hasScreenNote := false
	for _, s := range showtimes {
		if s.ScreenNote != "" {
			hasScreenNote = true
			break
		}
	}
	if !hasScreenNote {
		t.Fatal("expected at least one District v3 showtime to populate ScreenNote from premiumLabel")
	}
}

func TestParseMovieSSR_RealFixtureWithBOM(t *testing.T) {
	raw := readFixture(t, "district_sessions_MV203295_20261128.json")
	title, dates, showtimes, err := ParseMovieSSR(raw, "Hyderabad", "hyderabad", 12)
	if err != nil {
		t.Fatalf("ParseMovieSSR failed: %v", err)
	}
	if title != "Aakasamlo Oka Tara" {
		t.Errorf("title = %q", title)
	}
	if len(dates) != 6 {
		t.Errorf("dates len = %d, want 6", len(dates))
	}
	if len(showtimes) != 130 {
		t.Fatalf("showtimes len = %d, want 130 unique sessions", len(showtimes))
	}

	var found1041684ZeroAvail bool
	for _, s := range showtimes {
		if s.VenueCode == "1041684" && s.SessionID == "35464__1795869000__1138__2323826" {
			found1041684ZeroAvail = true
			if s.EncSessionID == "" {
				t.Errorf("expected preserved encSessionId on 1041684")
			}
			if s.AreaPrices["2137"] != 225 {
				t.Errorf("expected RECLINER (2137) price 225 even when sAvail==0, got %+v", s.AreaPrices)
			}
		}
	}
	if !found1041684ZeroAvail {
		t.Fatal("cinema 1041684 session with RECLINER sAvail==0 was filtered out or missing")
	}

	// Verify __NEXT_DATA__ wrapper form also works.
	wrapped := []byte(`{"props":{"pageProps":{"movieSessions":` + string(stripUTF8BOM(raw)) + `}}}`)
	_, _, wrappedShowtimes, err := ParseMovieSSR(wrapped, "Hyderabad", "hyderabad", 12)
	if err != nil || len(wrappedShowtimes) != 130 {
		t.Fatalf("wrapped ParseMovieSSR failed: len=%d err=%v", len(wrappedShowtimes), err)
	}

	// Verify live District SSR nesting: props.pageProps.data.serverState.movieSessions[frmtId].
	nested := []byte(`{"props":{"pageProps":{"data":{"serverState":{"movieSessions":{"wytk0xg7f7s":` + string(stripUTF8BOM(raw)) + `}}}}}}`)
	_, _, nestedShowtimes, err := ParseMovieSSR(nested, "Hyderabad", "hyderabad", 12)
	if err != nil || len(nestedShowtimes) != 130 {
		t.Fatalf("nested serverState.movieSessions ParseMovieSSR failed: len=%d err=%v", len(nestedShowtimes), err)
	}
}

func TestParseCinemaSSR_RealFixture(t *testing.T) {
	raw := readFixture(t, "district_cinema_ssr.json")
	venueTitle, dates, showtimes, err := ParseCinemaSSR(raw, "Hyderabad", "hyderabad", 12)
	if err != nil {
		t.Fatalf("ParseCinemaSSR failed: %v", err)
	}
	if venueTitle != "Bhujanga 70mm Hyderabad" {
		t.Errorf("venueTitle = %q", venueTitle)
	}
	if len(dates) == 0 || len(showtimes) != 2 {
		t.Fatalf("expected 2 showtimes and non-empty dates, got %d showtimes %v", len(showtimes), dates)
	}
	if showtimes[0].MovieTitle != "Bhogi" || showtimes[0].EncSessionID == "" || showtimes[0].VenueCode != "1101585" {
		t.Errorf("unexpected showtime[0]: %+v", showtimes[0])
	}
	if showtimes[1].MovieTitle != "Aakasamlo Oka Tara" || showtimes[1].ShowTimeIST != "09:00 PM" {
		t.Errorf("unexpected showtime[1]: %+v", showtimes[1])
	}
}

func TestClient_FetchSeatLayout_Expired412AndLiveContract(t *testing.T) {
	expiredFixture := readFixture(t, "district_select_seat_expired.json")
	var expiredEnvelope struct {
		Body json.RawMessage `json:"body"`
	}
	if err := json.Unmarshal(expiredFixture, &expiredEnvelope); err != nil {
		t.Fatalf("unmarshal expired fixture: %v", err)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusPreconditionFailed)
		_, _ = w.Write(expiredEnvelope.Body)
	}))
	defer srv.Close()

	client := NewClientWithURLs(srv.URL, "")
	show := &model.TrackedShow{
		VenueCode:  "1041684",
		SessionID:  "35464__1795869000__1138__2323826",
		ProviderID: "948",
		MovieCode:  "OBD9E8",
		FormatCode: "wytk0xg7f7s",
		ContentID:  "203295",
		CitySlug:   "hyderabad",
		CityID:     12,
		ShowDate:   "2026-11-28",
	}

	sm, status, _, showEnded, err := client.FetchSeatLayout(context.Background(), show)
	if err != nil {
		t.Fatalf("expected nil err on 412 showEnded, got %v", err)
	}
	if !showEnded || status != http.StatusPreconditionFailed || sm != nil {
		t.Fatalf("expected showEnded=true status=412 sm=nil, got showEnded=%v status=%d sm=%v", showEnded, status, sm)
	}

	// Test 200 OK headers, seed once, cookie override, and request payload, plus 429 Retry-After.
	seatFixture := readFixture(t, "district_seatlayout_1041684_2323826.json")
	var seedCalls int
	var guestTokens []string

	webSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seedCalls++
		http.SetCookie(w, &http.Cookie{Name: "d_seed", Value: "ok", Path: "/"})
		w.WriteHeader(http.StatusOK)
	}))
	defer webSrv.Close()

	apiSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/gw/consumer/movies/v1/select-seat" {
			if r.Header.Get("User-Agent") != "okhttp/4.12.0" ||
				r.Header.Get("api_source") != "district" ||
				r.Header.Get("x-app-type") != "ed_web" ||
				r.Header.Get("x-city-id") != "12" ||
				r.Header.Get("Content-Type") != "application/json; charset=utf-8" ||
				r.Header.Get("paytmCinemaId") != "1041684" {
				t.Errorf("missing required headers: %+v", r.Header)
			}
			guestTokens = append(guestTokens, r.Header.Get("x-guest-token"))
			if !strings.Contains(r.Header.Get("Cookie"), "custom=1") {
				t.Errorf("expected cookie override in Cookie header, got %q", r.Header.Get("Cookie"))
			}

			bodyBytes, _ := io.ReadAll(r.Body)
			var reqBody map[string]any
			_ = json.Unmarshal(bodyBytes, &reqBody)
			if reqBody["screenFormat"] != "2D" || reqBody["moviecode"] != "OBD9E8" {
				t.Errorf("unexpected select-seat body: %s", string(bodyBytes))
			}

			if len(guestTokens) == 2 {
				w.Header().Set("Retry-After", "45")
				w.WriteHeader(http.StatusTooManyRequests)
				return
			}
			_, _ = w.Write(seatFixture)
			return
		}
		if r.URL.Path == "/ssr" {
			_, _ = w.Write([]byte(`<html><head><script id="__NEXT_DATA__" type="application/json">{"ok":true}</script></head></html>`))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer apiSrv.Close()

	c2 := NewClientWithURLs(apiSrv.URL, webSrv.URL)
	c2.SetCookieOverride("custom=1")
	if !c2.HasCookieOverride() {
		t.Fatal("HasCookieOverride() should be true")
	}

	sm2, status2, _, ended2, err := c2.FetchSeatLayout(context.Background(), show)
	if err != nil || status2 != 200 || ended2 || sm2 == nil {
		t.Fatalf("first call failed: status=%d ended=%v err=%v", status2, ended2, err)
	}

	_, status3, retryAfter, ended3, err := c2.FetchSeatLayout(context.Background(), show)
	if err == nil || status3 != 429 || retryAfter != 45*time.Second || ended3 {
		t.Fatalf("expected 429 with Retry-After=45s, got status=%d retry=%v ended=%v err=%v", status3, retryAfter, ended3, err)
	}

	if seedCalls != 1 {
		t.Errorf("expected exactly 1 web seed call, got %d", seedCalls)
	}
	if len(guestTokens) != 2 || guestTokens[0] == "" || guestTokens[0] != guestTokens[1] {
		t.Errorf("guest token not generated once and reused: %v", guestTokens)
	}

	nextData, err := c2.FetchSSRPage(context.Background(), apiSrv.URL+"/ssr")
	if err != nil || string(nextData) != `{"ok":true}` {
		t.Fatalf("FetchSSRPage failed: data=%q err=%v", string(nextData), err)
	}
}

func TestParseShareURL(t *testing.T) {
	kind, contentID, cinemaID, citySlug, canonical, err := ParseShareURL("https://www.district.in/movies/bhogi-movie-tickets-in-hyderabad-MV196977?utm_source=share")
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if kind != "movie" || contentID != "196977" || cinemaID != "" || citySlug != "hyderabad" ||
		canonical != "https://www.district.in/movies/bhogi-movie-tickets-in-hyderabad-MV196977" {
		t.Fatalf("unexpected movie parse: %s %s %s %s %s", kind, contentID, cinemaID, citySlug, canonical)
	}

	kind, contentID, _, citySlug, canonical, err = ParseShareURL("https://www.district.in/movies/ramayana-movie-tickets-MV176276")
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if kind != "movie" || contentID != "176276" || citySlug != "" {
		t.Fatalf("unexpected movie without city parse: %s %s %s", kind, contentID, citySlug)
	}
	if got := CanonicalMovieShareURL(canonical, "hyderabad"); got != "https://www.district.in/movies/ramayana-movie-tickets-in-hyderabad-MV176276" {
		t.Fatalf("CanonicalMovieShareURL = %q", got)
	}

	kind, contentID, cinemaID, _, canonical, err = ParseShareURL("https://www.district.in/movies/bhujanga-70mm-hyderabad-CD1101585")
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if kind != "cinema" || contentID != "" || cinemaID != "1101585" || canonical != "https://www.district.in/movies/bhujanga-70mm-hyderabad-CD1101585" {
		t.Fatalf("unexpected cinema parse: %s %s %s %s", kind, contentID, cinemaID, canonical)
	}

	_, _, _, _, _, err = ParseShareURL("https://www.district.in/movies/seat-layout/Sv5grplFiK?encsessionid=abc")
	if err == nil || !strings.Contains(err.Error(), "District seat-layout URLs cannot be resolved directly") {
		t.Fatalf("expected seat-layout rejection error, got %v", err)
	}

	for _, bad := range []string{
		"http://www.district.in/movies/x-MV1",
		"https://attacker.example/x-MV1?district.in",
		"https://evil-district.in/movies/x-CD1",
		"https://user@www.district.in/movies/x-MV1",
	} {
		if _, _, _, _, _, err := ParseShareURL(bad); err == nil {
			t.Fatalf("expected ParseShareURL to reject %q", bad)
		}
	}

	if d := parseRetryAfter("31536000"); d != maxRetryAfter {
		t.Fatalf("parseRetryAfter huge secs = %v, want %v", d, maxRetryAfter)
	}
	if d := parseRetryAfter("999999999999999999"); d != maxRetryAfter {
		t.Fatalf("parseRetryAfter overflow secs = %v, want %v", d, maxRetryAfter)
	}
}
