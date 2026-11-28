package district

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"myseat/internal/model"
)

const (
	maxSeatRows  = 200
	maxSeatCells = 20000
	maxGridCol   = 500
)

func stripUTF8BOM(b []byte) []byte {
	return bytes.TrimPrefix(b, []byte{0xEF, 0xBB, 0xBF})
}

// flexInt accepts JSON numbers (5, 5.0), quoted numeric strings ("5", ""), or null.
type flexInt int

func (f *flexInt) UnmarshalJSON(data []byte) error {
	data = bytes.TrimSpace(data)
	if len(data) == 0 || bytes.Equal(data, []byte("null")) {
		*f = 0
		return nil
	}
	if data[0] == '"' {
		var s string
		if err := json.Unmarshal(data, &s); err != nil {
			return err
		}
		s = strings.TrimSpace(s)
		if s == "" {
			*f = 0
			return nil
		}
		if n, err := strconv.Atoi(s); err == nil {
			*f = flexInt(n)
			return nil
		}
		v, err := strconv.ParseFloat(s, 64)
		if err != nil {
			return err
		}
		*f = flexInt(int(v))
		return nil
	}
	if n, err := strconv.Atoi(string(data)); err == nil {
		*f = flexInt(n)
		return nil
	}
	var v float64
	if err := json.Unmarshal(data, &v); err != nil {
		return err
	}
	*f = flexInt(int(v))
	return nil
}

// flexFloat accepts JSON numbers, quoted numeric strings ("295.00", ""), or null.
type flexFloat float64

func (f *flexFloat) UnmarshalJSON(data []byte) error {
	data = bytes.TrimSpace(data)
	if len(data) == 0 || bytes.Equal(data, []byte("null")) {
		*f = 0
		return nil
	}
	if data[0] == '"' {
		var s string
		if err := json.Unmarshal(data, &s); err != nil {
			return err
		}
		s = strings.TrimSpace(s)
		if s == "" {
			*f = 0
			return nil
		}
		v, err := strconv.ParseFloat(s, 64)
		if err != nil {
			return err
		}
		*f = flexFloat(v)
		return nil
	}
	var v float64
	if err := json.Unmarshal(data, &v); err != nil {
		return err
	}
	*f = flexFloat(v)
	return nil
}

// flexString accepts JSON strings, numbers, or null without failing unmarshal.
type flexString string

func (f *flexString) UnmarshalJSON(data []byte) error {
	data = bytes.TrimSpace(data)
	if len(data) == 0 || bytes.Equal(data, []byte("null")) {
		*f = ""
		return nil
	}
	if data[0] == '"' {
		var s string
		if err := json.Unmarshal(data, &s); err != nil {
			return err
		}
		*f = flexString(strings.TrimSpace(s))
		return nil
	}
	*f = flexString(string(data))
	return nil
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if t := strings.TrimSpace(v); t != "" {
			return t
		}
	}
	return ""
}

func firstNonZero(vals ...int) int {
	for _, v := range vals {
		if v != 0 {
			return v
		}
	}
	return 0
}

type rawSeatLayoutResp struct {
	FreeSeating bool       `json:"freeSeating"`
	MCode       flexString `json:"mCode"`
	SeatLayout  struct {
		ColAreas struct {
			IntMinSeatID flexInt       `json:"intMinSeatId"`
			IntMaxSeatID flexInt       `json:"intMaxSeatId"`
			Count        flexInt       `json:"Count"`
			ObjArea      []rawSeatArea `json:"objArea"`
		} `json:"colAreas"`
	} `json:"seatLayout"`
}

type rawSeatArea struct {
	AreaDesc flexString   `json:"AreaDesc"`
	AreaCode flexString   `json:"AreaCode"`
	AreaNum  flexInt      `json:"AreaNum"`
	ObjRow   []rawSeatRow `json:"objRow"`
}

type rawSeatRow struct {
	GridRowId flexString `json:"GridRowId"`
	PhyRowId  flexString `json:"PhyRowId"`
	ObjSeat   []rawSeat  `json:"objSeat"`
}

type rawSeat struct {
	GridSeatNum       flexInt    `json:"GridSeatNum"`
	SeatStatus        flexString `json:"SeatStatus"`
	SeatNumber        flexString `json:"seatNumber"`
	DisplaySeatNumber flexString `json:"displaySeatNumber"`
	HighlightSeat     flexString `json:"highlightSeat"`
	GroupedPosition   flexString `json:"groupedPosition"`
}

func ParseSeatLayout(rawJSON []byte, areaPrices map[string]float64, fetchedAtMs int64) (*model.NormalizedSeatMap, error) {
	rawJSON = stripUTF8BOM(rawJSON)
	var doc rawSeatLayoutResp
	if err := json.Unmarshal(rawJSON, &doc); err != nil {
		return nil, fmt.Errorf("district seatlayout decode: %w", err)
	}
	if doc.FreeSeating {
		return nil, errors.New("district free seating showtime has no seat layout")
	}
	if len(doc.SeatLayout.ColAreas.ObjArea) == 0 {
		return nil, errors.New("district seat layout has no areas")
	}

	parsedRows := make([]model.SeatRow, 0, 32)
	maxColumns := 0
	totalCells := 0
	hasUnknown := false
	unknownSeen := make(map[string]struct{})
	unknownCodes := []string{}

	// District delivers objArea back-of-hall first regardless of AreaNum direction (e.g. MovieMax uses 1=RECLINER..4=CLASSIC).
	for _, area := range doc.SeatLayout.ColAreas.ObjArea {
		var price float64
		if areaPrices != nil {
			if p, ok := areaPrices[string(area.AreaCode)]; ok {
				price = p
			} else if p, ok := areaPrices[string(area.AreaDesc)]; ok {
				price = p
			}
		}
		if math.IsNaN(price) || math.IsInf(price, 0) || price < 0 {
			price = 0
		}

		hasPrevRealInArea := false
		prevGridRowID := 0
		prevGridErr := error(errors.New("none"))
		sawBlankAfterPrevReal := false
		seenRowLabels := make(map[string]int)
		areaRowNum := 0

		for _, row := range area.ObjRow {
			if len(row.ObjSeat) == 0 {
				if hasPrevRealInArea {
					sawBlankAfterPrevReal = true
				}
				continue
			}
			if len(parsedRows) >= maxSeatRows || totalCells+len(row.ObjSeat) > maxSeatCells {
				return nil, fmt.Errorf("district seat layout exceeds safe bounds (rows=%d cells=%d)", len(parsedRows)+1, totalCells+len(row.ObjSeat))
			}
			totalCells += len(row.ObjSeat)

			areaRowNum++
			gridRowID, gridErr := strconv.Atoi(string(row.GridRowId))
			if hasPrevRealInArea {
				jumped := gridErr == nil && prevGridErr == nil && absInt(gridRowID-prevGridRowID) > 1
				if sawBlankAfterPrevReal || jumped {
					parsedRows[len(parsedRows)-1].AisleGapAfter = true
				}
			}
			hasPrevRealInArea = true
			prevGridRowID = gridRowID
			prevGridErr = gridErr
			sawBlankAfterPrevReal = false

			seats := make([]rawSeat, len(row.ObjSeat))
			copy(seats, row.ObjSeat)
			sort.SliceStable(seats, func(i, j int) bool {
				return seats[i].GridSeatNum < seats[j].GridSeatNum
			})

			cells := make([]model.SeatCell, len(seats))
			groupCounts := make(map[string]int)
			groupNonFree := make(map[string]bool)

			for i, s := range seats {
				colIdx := int(s.GridSeatNum)
				if colIdx < 0 {
					colIdx = 0
				} else if colIdx > maxGridCol {
					colIdx = maxGridCol
				}
				if colIdx > maxColumns {
					maxColumns = colIdx
				}

				code := string(s.SeatStatus)
				var state string
				switch code {
				case "0":
					state = model.SeatFree
				case "1", "3", "1002":
					state = model.SeatSold
				case "1000", "1001":
					state = model.SeatUnavailable
				default:
					state = model.SeatUnavailable
					hasUnknown = true
					if _, exists := unknownSeen[code]; !exists {
						unknownSeen[code] = struct{}{}
						unknownCodes = append(unknownCodes, code)
					}
				}

				gp := string(s.GroupedPosition)
				if gp != "" {
					groupCounts[gp]++
					if state != model.SeatFree {
						groupNonFree[gp] = true
					}
				}

				cells[i] = model.SeatCell{
					ColumnIndex:   colIdx,
					DisplayNumber: firstNonEmpty(string(s.DisplaySeatNumber), string(s.SeatNumber)),
					State:         state,
					IsBestseller:  s.HighlightSeat == "bestSeat",
				}
			}

			// Couple seats sharing groupedPosition must both be free or both sold.
			for i, s := range seats {
				gp := string(s.GroupedPosition)
				if gp != "" && groupCounts[gp] >= 2 && groupNonFree[gp] {
					cells[i].State = model.SeatSold
				}
			}

			rowLabel := strings.TrimSpace(string(row.PhyRowId))
			if rowLabel == "" {
				for _, s := range seats {
					if inferred := inferRowLabelFromSeat(string(s.DisplaySeatNumber), string(s.SeatNumber)); inferred != "" {
						rowLabel = inferred
						break
					}
				}
				if rowLabel == "" {
					rowLabel = fmt.Sprintf("R%d", areaRowNum)
				}
			}
			seenRowLabels[rowLabel]++
			if seenRowLabels[rowLabel] > 1 {
				rowLabel = fmt.Sprintf("%s#%d", rowLabel, seenRowLabels[rowLabel])
			}

			parsedRows = append(parsedRows, model.SeatRow{
				AreaLabel: string(area.AreaDesc),
				RowLabel:  rowLabel,
				Price:     price,
				Cells:     cells,
			})
		}
	}

	if len(parsedRows) == 0 {
		return nil, errors.New("district seat layout has no seat rows")
	}

	totalRows := len(parsedRows)
	for i := range parsedRows {
		parsedRows[i].ScreenRowIndex = totalRows - 1 - i
	}

	return &model.NormalizedSeatMap{
		Rows:               parsedRows,
		MaxColumns:         maxColumns,
		HasUnknownStatuses: hasUnknown,
		UnknownStatusCodes: unknownCodes,
		FetchedAtMs:        fetchedAtMs,
	}, nil
}

func absInt(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

func inferRowLabelFromSeat(displaySeatNum, seatNum string) string {
	disp := strings.TrimSpace(displaySeatNum)
	if disp == "" {
		return ""
	}
	num := strings.TrimSpace(seatNum)
	if num != "" && strings.HasSuffix(disp, num) {
		if prefix := strings.TrimSpace(strings.TrimSuffix(disp, num)); prefix != "" {
			return prefix
		}
	}
	if prefix := strings.TrimSpace(strings.TrimRight(disp, "0123456789")); prefix != "" && prefix != disp {
		return prefix
	}
	return ""
}

func dedupStrings(items []string) []string {
	seen := make(map[string]struct{}, len(items))
	out := make([]string, 0, len(items))
	for _, item := range items {
		s := strings.TrimSpace(item)
		if s == "" {
			continue
		}
		if _, ok := seen[s]; ok {
			continue
		}
		seen[s] = struct{}{}
		out = append(out, s)
	}
	return out
}

func containsFormatToken(existing, candidate string) bool {
	for _, part := range strings.Split(existing, ",") {
		if strings.EqualFold(strings.TrimSpace(part), strings.TrimSpace(candidate)) {
			return true
		}
	}
	return false
}

func ParseCities(rawJSON []byte) ([]model.CityDTO, error) {
	rawJSON = stripUTF8BOM(rawJSON)
	var doc struct {
		Data struct {
			Cities []struct {
				ID    flexInt    `json:"id"`
				Name  flexString `json:"name"`
				Value flexString `json:"value"`
			} `json:"cities"`
			TopCities []flexInt `json:"topCities"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rawJSON, &doc); err != nil {
		return nil, fmt.Errorf("district cities decode: %w", err)
	}

	byID := make(map[int]model.CityDTO, len(doc.Data.Cities))
	all := make([]model.CityDTO, 0, len(doc.Data.Cities))
	for _, c := range doc.Data.Cities {
		id := int(c.ID)
		dto := model.CityDTO{
			ID:   id,
			Name: string(c.Name),
			Slug: string(c.Value),
		}
		byID[id] = dto
		all = append(all, dto)
	}

	seen := make(map[int]bool, len(doc.Data.TopCities))
	out := make([]model.CityDTO, 0, len(all))
	for _, topID := range doc.Data.TopCities {
		id := int(topID)
		if dto, ok := byID[id]; ok && !seen[id] {
			seen[id] = true
			out = append(out, dto)
		}
	}
	for _, dto := range all {
		if !seen[dto.ID] {
			out = append(out, dto)
		}
	}
	return out, nil
}

func ParseCinemas(rawJSON []byte) ([]model.CinemaDTO, error) {
	rawJSON = stripUTF8BOM(rawJSON)
	var doc struct {
		Data struct {
			Cinemas []struct {
				ID      flexString `json:"id"`
				Name    flexString `json:"name"`
				Label   flexString `json:"label"`
				Address flexString `json:"address"`
			} `json:"cinemas"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rawJSON, &doc); err != nil {
		return nil, fmt.Errorf("district cinemas decode: %w", err)
	}

	seen := make(map[string]bool, len(doc.Data.Cinemas))
	out := make([]model.CinemaDTO, 0, len(doc.Data.Cinemas))
	for _, c := range doc.Data.Cinemas {
		id := string(c.ID)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, model.CinemaDTO{
			ID:      id,
			Name:    firstNonEmpty(string(c.Name), string(c.Label)),
			Address: string(c.Address),
		})
	}
	return out, nil
}

func ParseMovies(rawJSON []byte) ([]model.DiscoveredMovieDTO, error) {
	rawJSON = stripUTF8BOM(rawJSON)
	var doc struct {
		Data struct {
			Movies []struct {
				ID         flexString   `json:"id"`
				FrmtID     flexString   `json:"frmtId"`
				ContentID  flexString   `json:"contentId"`
				Name       flexString   `json:"name"`
				Label      flexString   `json:"label"`
				Lang       flexString   `json:"lang"`
				ScrnFmt    flexString   `json:"scrnFmt"`
				Grn        []flexString `json:"grn"`
				ImgPath    flexString   `json:"imgPath"`
				AppImgPath flexString   `json:"appImgPath"`
			} `json:"movies"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rawJSON, &doc); err != nil {
		return nil, fmt.Errorf("district movies decode: %w", err)
	}

	indexByID := make(map[string]int, len(doc.Data.Movies))
	out := make([]model.DiscoveredMovieDTO, 0, len(doc.Data.Movies))
	for _, m := range doc.Data.Movies {
		movieID := firstNonEmpty(string(m.FrmtID), string(m.ID))
		fmtVal := firstNonEmpty(string(m.ScrnFmt), "2D")
		if idx, exists := indexByID[movieID]; exists {
			if fmtVal != "" && !containsFormatToken(out[idx].Format, fmtVal) {
				if out[idx].Format == "" {
					out[idx].Format = fmtVal
				} else {
					out[idx].Format += ", " + fmtVal
				}
			}
			continue
		}
		genres := make([]string, len(m.Grn))
		for i, g := range m.Grn {
			genres[i] = string(g)
		}
		indexByID[movieID] = len(out)
		out = append(out, model.DiscoveredMovieDTO{
			Provider:  model.ProviderDistrict,
			MovieID:   movieID,
			ContentID: string(m.ContentID),
			Title:     firstNonEmpty(string(m.Name), string(m.Label)),
			Language:  string(m.Lang),
			Genre:     strings.Join(genres, ", "),
			Format:    fmtVal,
			PosterURL: firstNonEmpty(string(m.AppImgPath), string(m.ImgPath)),
		})
	}
	return out, nil
}

type districtArea struct {
	Code   flexString `json:"code"`
	Label  flexString `json:"label"`
	Price  flexFloat  `json:"price"`
	SAvail flexInt    `json:"sAvail"`
	STotal flexInt    `json:"sTotal"`
}

type districtSession struct {
	SID           flexString     `json:"sid"`
	PID           flexInt        `json:"pid"`
	CID           flexInt        `json:"cid"`
	MID           flexString     `json:"mid"`
	MCD           flexString     `json:"mcd"`
	FID           flexString     `json:"fid"`
	ShowTime      flexString     `json:"showTime"`
	ShowTimeLocal flexString     `json:"showTimeLocal"`
	ShowTimeISO   flexString     `json:"showTimeISO"`
	EncSessionID  flexString     `json:"encSessionId"`
	ContentID     flexString     `json:"contentId"`
	ScrnFmt       flexString     `json:"scrnFmt"`
	Lang          flexString     `json:"lang"`
	PremiumLabel  flexString     `json:"premiumLabel"`
	SAvail        flexInt        `json:"sAvail"`
	STotal        flexInt        `json:"sTotal"`
	Areas         []districtArea `json:"areas"`
}

func extractAreaPrices(areas []districtArea) map[string]float64 {
	prices := make(map[string]float64, len(areas))
	for _, a := range areas {
		key := string(a.Code)
		if key == "" {
			key = strings.TrimSpace(string(a.Label))
		}
		if key != "" {
			prices[key] = float64(a.Price)
		}
	}
	return prices
}

func synthesizeEncSessionID(cid int, sid, mid string) string {
	return fmt.Sprintf("%d-%s-%s-%d", cid, sid, strings.ToLower(mid), cid)
}

func parseUTCWallClock(raw string) (int64, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, errors.New("empty showTime")
	}
	for _, layout := range []string{"2006-01-02T15:04", "2006-01-02T15:04:05"} {
		if t, err := time.ParseInLocation(layout, raw, time.UTC); err == nil {
			return t.UnixMilli(), nil
		}
	}
	return 0, fmt.Errorf("unrecognized UTC showTime %q", raw)
}

func parseSSRShowTime(isoStr, localStr, utcStr string) (int64, error) {
	if s := strings.TrimSpace(isoStr); s != "" {
		if t, err := time.Parse(time.RFC3339, s); err == nil {
			return t.UnixMilli(), nil
		}
	}
	if s := strings.TrimSpace(localStr); s != "" {
		for _, layout := range []string{"2006-01-02T15:04:05", "2006-01-02T15:04"} {
			if t, err := time.ParseInLocation(layout, s, model.ISTLocation()); err == nil {
				return t.UnixMilli(), nil
			}
		}
	}
	return parseUTCWallClock(utcStr)
}

func ParseShowtimesV3(rawJSON []byte, city, citySlug string, cityID int) (string, []string, []model.DiscoveredShowtimeDTO, error) {
	rawJSON = stripUTF8BOM(rawJSON)
	var doc struct {
		Meta struct {
			Movies []struct {
				ID        flexString `json:"id"`
				FrmtID    flexString `json:"frmtId"`
				Name      flexString `json:"name"`
				Label     flexString `json:"label"`
				Lang      flexString `json:"lang"`
				ScrnFmt   flexString `json:"scrnFmt"`
				ContentID flexString `json:"contentId"`
			} `json:"movies"`
			Cinemas []struct {
				ID      flexInt    `json:"id"`
				Name    flexString `json:"name"`
				Label   flexString `json:"label"`
				City    flexString `json:"city"`
				CityID  flexInt    `json:"cityId"`
				CityKey flexString `json:"city_key"`
			} `json:"cinemas"`
		} `json:"meta"`
		Data struct {
			CinemasOrder []flexInt `json:"cinemasOrder"`
			SessionDates []string  `json:"sessionDates"`
		} `json:"data"`
		PageData struct {
			Sessions map[string][]districtSession `json:"sessions"`
		} `json:"pageData"`
	}
	if err := json.Unmarshal(rawJSON, &doc); err != nil {
		return "", nil, nil, fmt.Errorf("district v3 showtimes decode: %w", err)
	}

	var movieTitle, movieFrmtID, movieContentID, movieLang, movieFmt string
	if len(doc.Meta.Movies) > 0 {
		m := doc.Meta.Movies[0]
		movieTitle = firstNonEmpty(string(m.Name), string(m.Label))
		movieFrmtID = firstNonEmpty(string(m.FrmtID), string(m.ID))
		movieContentID = string(m.ContentID)
		movieLang = string(m.Lang)
		movieFmt = string(m.ScrnFmt)
	}

	type cinemaMeta struct {
		name    string
		city    string
		cityID  int
		cityKey string
	}
	cinemaMap := make(map[string]cinemaMeta, len(doc.Meta.Cinemas))
	orderedKeys := make([]string, 0, len(doc.PageData.Sessions))
	seenKey := make(map[string]bool, len(doc.PageData.Sessions))

	for _, c := range doc.Meta.Cinemas {
		k := strconv.Itoa(int(c.ID))
		cinemaMap[k] = cinemaMeta{
			name:    firstNonEmpty(string(c.Name), string(c.Label)),
			city:    string(c.City),
			cityID:  int(c.CityID),
			cityKey: string(c.CityKey),
		}
	}
	for _, cid := range doc.Data.CinemasOrder {
		k := strconv.Itoa(int(cid))
		if _, ok := doc.PageData.Sessions[k]; ok && !seenKey[k] {
			seenKey[k] = true
			orderedKeys = append(orderedKeys, k)
		}
	}
	for _, c := range doc.Meta.Cinemas {
		k := strconv.Itoa(int(c.ID))
		if _, ok := doc.PageData.Sessions[k]; ok && !seenKey[k] {
			seenKey[k] = true
			orderedKeys = append(orderedKeys, k)
		}
	}
	var extraKeys []string
	for k := range doc.PageData.Sessions {
		if !seenKey[k] {
			extraKeys = append(extraKeys, k)
		}
	}
	sort.Strings(extraKeys)
	orderedKeys = append(orderedKeys, extraKeys...)

	showtimes := make([]model.DiscoveredShowtimeDTO, 0)
	for _, cidKey := range orderedKeys {
		cm := cinemaMap[cidKey]
		for _, s := range doc.PageData.Sessions[cidKey] {
			ms, err := parseUTCWallClock(string(s.ShowTime))
			if err != nil {
				return "", nil, nil, err
			}
			ist := time.UnixMilli(ms).In(model.ISTLocation())

			resolvedCity := firstNonEmpty(city, cm.city)
			resolvedSlug := firstNonEmpty(citySlug, cm.cityKey)
			if resolvedSlug == "" && resolvedCity != "" {
				resolvedSlug = strings.ToLower(strings.ReplaceAll(resolvedCity, " ", "-"))
			}
			resolvedCityID := firstNonZero(cityID, cm.cityID, defaultCityID)

			cid := int(s.CID)
			pid := int(s.PID)
			sid := string(s.SID)
			mid := string(s.MID)

			encID := strings.TrimSpace(string(s.EncSessionID))
			if encID == "" {
				encID = synthesizeEncSessionID(cid, sid, mid)
			}
			frmtID := firstNonEmpty(string(s.FID), movieFrmtID)

			showtimes = append(showtimes, model.DiscoveredShowtimeDTO{
				Provider:     model.ProviderDistrict,
				MovieTitle:   movieTitle,
				MovieID:      frmtID,
				ContentID:    firstNonEmpty(string(s.ContentID), movieContentID),
				City:         resolvedCity,
				CitySlug:     resolvedSlug,
				CityID:       resolvedCityID,
				VenueName:    cm.name,
				VenueCode:    strconv.Itoa(cid),
				SessionID:    sid,
				ProviderID:   strconv.Itoa(pid),
				MovieCode:    mid,
				FormatCode:   frmtID,
				EncSessionID: encID,
				ShowTimeMs:   ms,
				ShowTimeIST:  ist.Format("03:04 PM"),
				ShowDate:     ist.Format("2006-01-02"),
				DateCode:     ist.Format("20060102"),
				Format:       firstNonEmpty(string(s.ScrnFmt), movieFmt, "2D"),
				Language:     firstNonEmpty(string(s.Lang), movieLang),
				ScreenNote:   strings.TrimSpace(string(s.PremiumLabel)),
				AreaPrices:   extractAreaPrices(s.Areas),
			})
		}
	}

	return movieTitle, dedupStrings(doc.Data.SessionDates), showtimes, nil
}

type movieSSRPayload struct {
	EntityCode flexString `json:"entityCode"`
	Meta       struct {
		Movie struct {
			ContentID       flexString `json:"content_id"`
			Name            flexString `json:"name"`
			PrimaryLanguage flexString `json:"primary_language"`
		} `json:"movie"`
		Movies []struct {
			Name      flexString `json:"name"`
			FrmtID    flexString `json:"frmtId"`
			ContentID flexString `json:"contentId"`
			Lang      flexString `json:"lang"`
			ScrnFmt   flexString `json:"scrnFmt"`
		} `json:"movies"`
	} `json:"meta"`
	Data struct {
		SessionDates []string `json:"sessionDates"`
	} `json:"data"`
	PageData struct {
		NearbyCinemas []movieSSRCinema `json:"nearbyCinemas"`
		FarCinemas    []movieSSRCinema `json:"farCinemas"`
	} `json:"pageData"`
}

type movieSSRCinema struct {
	ID         flexInt `json:"id"`
	CinemaInfo struct {
		Name    flexString `json:"name"`
		Label   flexString `json:"label"`
		City    flexString `json:"city"`
		CityID  flexInt    `json:"cityId"`
		CityKey flexString `json:"cityKey"`
	} `json:"cinemaInfo"`
	Sessions []districtSession `json:"sessions"`
}

func extractMovieSSRPayload(rawJSON []byte) (movieSSRPayload, error) {
	var direct movieSSRPayload
	if err := json.Unmarshal(rawJSON, &direct); err == nil {
		if len(direct.PageData.NearbyCinemas) > 0 || len(direct.PageData.FarCinemas) > 0 || direct.Meta.Movie.Name != "" {
			return direct, nil
		}
	}

	var nextWrap struct {
		Props struct {
			PageProps struct {
				Meta          json.RawMessage `json:"meta"`
				Data          json.RawMessage `json:"data"`
				PageData      json.RawMessage `json:"pageData"`
				EntityCode    string          `json:"entityCode"`
				MovieSessions json.RawMessage `json:"movieSessions"`
			} `json:"pageProps"`
		} `json:"props"`
	}
	if err := json.Unmarshal(rawJSON, &nextWrap); err != nil {
		return movieSSRPayload{}, fmt.Errorf("district movie SSR decode: %w", err)
	}

	pp := nextWrap.Props.PageProps
	for _, candidate := range []json.RawMessage{pp.MovieSessions, pp.Data} {
		if len(candidate) > 0 {
			var p movieSSRPayload
			if err := json.Unmarshal(candidate, &p); err == nil && (len(p.PageData.NearbyCinemas) > 0 || len(p.PageData.FarCinemas) > 0 || p.Meta.Movie.Name != "") {
				return p, nil
			}
		}
	}

	// Some SSR pages place movieSessions inside props.pageProps.data.serverState[key]
	// or nested under props.pageProps.data.serverState.movieSessions[frmtId].
	if len(pp.Data) > 0 {
		var dataWrap struct {
			ServerState map[string]json.RawMessage `json:"serverState"`
		}
		if err := json.Unmarshal(pp.Data, &dataWrap); err == nil {
			for _, stateRaw := range dataWrap.ServerState {
				var p movieSSRPayload
				if err := json.Unmarshal(stateRaw, &p); err == nil && (len(p.PageData.NearbyCinemas) > 0 || len(p.PageData.FarCinemas) > 0 || p.Meta.Movie.Name != "") {
					return p, nil
				}
				var nested map[string]json.RawMessage
				if err := json.Unmarshal(stateRaw, &nested); err == nil {
					for _, nestedRaw := range nested {
						var np movieSSRPayload
						if err := json.Unmarshal(nestedRaw, &np); err == nil && (len(np.PageData.NearbyCinemas) > 0 || len(np.PageData.FarCinemas) > 0 || np.Meta.Movie.Name != "") {
							return np, nil
						}
					}
				}
			}
		}
	}

	// Try pageProps directly as movieSSRPayload.
	var pagePropsBytes []byte
	var rawProps struct {
		Props struct {
			PageProps json.RawMessage `json:"pageProps"`
		} `json:"props"`
	}
	if err := json.Unmarshal(rawJSON, &rawProps); err == nil && len(rawProps.Props.PageProps) > 0 {
		pagePropsBytes = rawProps.Props.PageProps
		var p movieSSRPayload
		if err := json.Unmarshal(pagePropsBytes, &p); err == nil && (len(p.PageData.NearbyCinemas) > 0 || len(p.PageData.FarCinemas) > 0 || p.Meta.Movie.Name != "") {
			return p, nil
		}
	}

	return movieSSRPayload{}, errors.New("district movie SSR payload not found")
}

func ParseMovieSSR(rawJSON []byte, city, citySlug string, cityID int) (string, []string, []model.DiscoveredShowtimeDTO, error) {
	rawJSON = stripUTF8BOM(rawJSON)
	doc, err := extractMovieSSRPayload(rawJSON)
	if err != nil {
		return "", nil, nil, err
	}

	movieTitle := string(doc.Meta.Movie.Name)
	contentID := string(doc.Meta.Movie.ContentID)
	movieLang := string(doc.Meta.Movie.PrimaryLanguage)
	var fallbackFrmtID, fallbackFmt string
	if len(doc.Meta.Movies) > 0 {
		movieTitle = firstNonEmpty(movieTitle, string(doc.Meta.Movies[0].Name))
		contentID = firstNonEmpty(contentID, string(doc.Meta.Movies[0].ContentID))
		movieLang = firstNonEmpty(movieLang, string(doc.Meta.Movies[0].Lang))
		fallbackFrmtID = string(doc.Meta.Movies[0].FrmtID)
		fallbackFmt = string(doc.Meta.Movies[0].ScrnFmt)
	}

	allCinemas := make([]movieSSRCinema, 0, len(doc.PageData.NearbyCinemas)+len(doc.PageData.FarCinemas))
	allCinemas = append(allCinemas, doc.PageData.NearbyCinemas...)
	allCinemas = append(allCinemas, doc.PageData.FarCinemas...)

	seenSID := make(map[string]bool)
	showtimes := make([]model.DiscoveredShowtimeDTO, 0)

	for _, c := range allCinemas {
		venueName := firstNonEmpty(string(c.CinemaInfo.Name), string(c.CinemaInfo.Label))
		for _, s := range c.Sessions {
			sid := string(s.SID)
			if sid == "" || seenSID[sid] {
				continue
			}
			seenSID[sid] = true

			ms, err := parseSSRShowTime(string(s.ShowTimeISO), string(s.ShowTimeLocal), string(s.ShowTime))
			if err != nil {
				return "", nil, nil, err
			}
			ist := time.UnixMilli(ms).In(model.ISTLocation())

			cid := firstNonZero(int(s.CID), int(c.ID))
			pid := int(s.PID)
			mid := string(s.MID)
			encID := strings.TrimSpace(string(s.EncSessionID))
			if encID == "" {
				encID = synthesizeEncSessionID(cid, sid, mid)
			}
			frmtID := firstNonEmpty(string(s.FID), string(s.MCD), fallbackFrmtID, string(doc.EntityCode))

			resolvedCity := firstNonEmpty(city, string(c.CinemaInfo.City))
			resolvedSlug := firstNonEmpty(citySlug, string(c.CinemaInfo.CityKey))
			if resolvedSlug == "" && resolvedCity != "" {
				resolvedSlug = strings.ToLower(strings.ReplaceAll(resolvedCity, " ", "-"))
			}

			showtimes = append(showtimes, model.DiscoveredShowtimeDTO{
				Provider:     model.ProviderDistrict,
				MovieTitle:   movieTitle,
				MovieID:      frmtID,
				ContentID:    firstNonEmpty(string(s.ContentID), contentID),
				City:         resolvedCity,
				CitySlug:     resolvedSlug,
				CityID:       firstNonZero(cityID, int(c.CinemaInfo.CityID), defaultCityID),
				VenueName:    venueName,
				VenueCode:    strconv.Itoa(cid),
				SessionID:    sid,
				ProviderID:   strconv.Itoa(pid),
				MovieCode:    mid,
				FormatCode:   frmtID,
				EncSessionID: encID,
				ShowTimeMs:   ms,
				ShowTimeIST:  ist.Format("03:04 PM"),
				ShowDate:     ist.Format("2006-01-02"),
				DateCode:     ist.Format("20060102"),
				Format:       firstNonEmpty(string(s.ScrnFmt), fallbackFmt, "2D"),
				Language:     firstNonEmpty(string(s.Lang), movieLang),
				ScreenNote:   strings.TrimSpace(string(s.PremiumLabel)),
				AreaPrices:   extractAreaPrices(s.Areas),
			})
		}
	}

	return movieTitle, dedupStrings(doc.Data.SessionDates), showtimes, nil
}

func ParseCinemaSSR(rawJSON []byte, city, citySlug string, cityID int) (string, []string, []model.DiscoveredShowtimeDTO, error) {
	rawJSON = stripUTF8BOM(rawJSON)
	var doc struct {
		Props struct {
			PageProps struct {
				Data struct {
					CinemaID    flexString `json:"cinemaId"`
					CinemaName  flexString `json:"cinemaName"`
					CityName    flexString `json:"cityName"`
					CityLabel   flexString `json:"cityLabel"`
					ServerState map[string]struct {
						Data struct {
							SessionDates []string `json:"sessionDates"`
						} `json:"data"`
						ArrangedSessions []struct {
							EntityCode flexString        `json:"entityCode"`
							CinemaID   flexString        `json:"cinemaId"`
							EntityName flexString        `json:"entityName"`
							Sessions   []districtSession `json:"sessions"`
						} `json:"arrangedSessions"`
					} `json:"serverState"`
				} `json:"data"`
			} `json:"pageProps"`
		} `json:"props"`
	}
	if err := json.Unmarshal(rawJSON, &doc); err != nil {
		return "", nil, nil, fmt.Errorf("district cinema SSR decode: %w", err)
	}

	d := doc.Props.PageProps.Data
	cidStr := string(d.CinemaID)
	cinemaName := string(d.CinemaName)
	state, ok := d.ServerState[cidStr]
	if !ok {
		// Fall back to first serverState entry if cinemaId key differs.
		for _, v := range d.ServerState {
			state = v
			ok = true
			break
		}
	}
	if !ok {
		return cinemaName, nil, nil, errors.New("district cinema SSR missing serverState")
	}

	resolvedCity := firstNonEmpty(city, string(d.CityLabel), string(d.CityName))
	resolvedSlug := firstNonEmpty(citySlug, string(d.CityName))
	if resolvedSlug == "" && resolvedCity != "" {
		resolvedSlug = strings.ToLower(strings.ReplaceAll(resolvedCity, " ", "-"))
	}
	resolvedCityID := firstNonZero(cityID, defaultCityID)

	seenSID := make(map[string]bool)
	dates := dedupStrings(state.Data.SessionDates)
	dateSeen := make(map[string]bool, len(dates))
	for _, dt := range dates {
		dateSeen[dt] = true
	}

	showtimes := make([]model.DiscoveredShowtimeDTO, 0)
	for _, arr := range state.ArrangedSessions {
		for _, s := range arr.Sessions {
			sid := string(s.SID)
			if sid == "" || seenSID[sid] {
				continue
			}
			seenSID[sid] = true

			ms, err := parseSSRShowTime(string(s.ShowTimeISO), string(s.ShowTimeLocal), string(s.ShowTime))
			if err != nil {
				return "", nil, nil, err
			}
			ist := time.UnixMilli(ms).In(model.ISTLocation())
			showDate := ist.Format("2006-01-02")
			if !dateSeen[showDate] {
				dateSeen[showDate] = true
				dates = append(dates, showDate)
			}

			cid := int(s.CID)
			if cid == 0 {
				cid, _ = strconv.Atoi(cidStr)
			}
			pid := int(s.PID)
			mid := string(s.MID)
			encID := strings.TrimSpace(string(s.EncSessionID))
			if encID == "" {
				encID = synthesizeEncSessionID(cid, sid, mid)
			}
			frmtID := firstNonEmpty(string(s.FID), string(s.MCD))

			showtimes = append(showtimes, model.DiscoveredShowtimeDTO{
				Provider:     model.ProviderDistrict,
				MovieTitle:   string(arr.EntityName),
				MovieID:      frmtID,
				ContentID:    firstNonEmpty(string(s.ContentID), string(arr.EntityCode)),
				City:         resolvedCity,
				CitySlug:     resolvedSlug,
				CityID:       resolvedCityID,
				VenueName:    cinemaName,
				VenueCode:    strconv.Itoa(cid),
				SessionID:    sid,
				ProviderID:   strconv.Itoa(pid),
				MovieCode:    mid,
				FormatCode:   frmtID,
				EncSessionID: encID,
				ShowTimeMs:   ms,
				ShowTimeIST:  ist.Format("03:04 PM"),
				ShowDate:     showDate,
				DateCode:     ist.Format("20060102"),
				Format:       firstNonEmpty(string(s.ScrnFmt), "2D"),
				Language:     string(s.Lang),
				ScreenNote:   strings.TrimSpace(string(s.PremiumLabel)),
				AreaPrices:   extractAreaPrices(s.Areas),
			})
		}
	}

	return cinemaName, dates, showtimes, nil
}
