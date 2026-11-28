package bms

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"myseat/internal/model"
)

const (
	maxSeatRows  = 200
	maxSeatCells = 20000
)

type areaMeta struct {
	Label   string
	CatCode string
}

func ParseSeatLayout(strData string, areaPrices map[string]float64, fetchedAtMs int64) (*model.NormalizedSeatMap, error) {
	sections := strings.SplitN(strData, "||", 2)
	if len(sections) < 2 {
		return nil, fmt.Errorf("bms strData missing '||' separator")
	}

	areaMap := make(map[string]areaMeta)
	for _, entry := range strings.Split(sections[0], "|") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		parts := strings.Split(entry, ":")
		if len(parts) < 3 {
			continue
		}
		label := strings.TrimSpace(parts[0])
		areaID := strings.TrimSpace(parts[1])
		catCode := strings.TrimSpace(parts[2])
		if areaID != "" {
			areaMap[areaID] = areaMeta{Label: label, CatCode: catCode}
		}
	}

	var rows []model.SeatRow
	unknownSeen := make(map[string]struct{})
	unknownCodes := []string{}
	hasUnknown := false
	maxCols := 0
	totalCells := 0
	pendingGap := false

	for _, rawRow := range strings.Split(sections[1], "|") {
		rawRow = strings.TrimSpace(rawRow)
		if rawRow == "" {
			continue
		}
		fields := strings.Split(rawRow, ":")
		if len(fields) < 3 {
			continue
		}

		rowLabel := strings.TrimSpace(fields[1])
		tokens := fields[2:]

		if rowLabel == "-" || isAllZeroRow(tokens, areaMap) {
			if len(rows) > 0 {
				pendingGap = true
			}
			continue
		}

		if len(rows) >= maxSeatRows || totalCells+len(tokens) > maxSeatCells {
			return nil, fmt.Errorf("bms seat layout exceeds safe bounds (rows=%d cells=%d)", len(rows)+1, totalCells+len(tokens))
		}
		totalCells += len(tokens)

		if pendingGap && len(rows) > 0 {
			rows[len(rows)-1].AisleGapAfter = true
			pendingGap = false
		}

		cells := make([]model.SeatCell, 0, len(tokens))
		rowAreaID := ""
		for colIdx, tok := range tokens {
			areaID, statusChar, displayNum := parseSeatToken(tok, areaMap)
			if rowAreaID == "" && areaID != "" {
				rowAreaID = areaID
			}

			state := model.SeatUnavailable
			isBestseller := false
			switch statusChar {
			case '0':
				state = model.SeatGangway
			case '1':
				state = model.SeatFree
			case '4':
				state = model.SeatFree
				isBestseller = true
			case '2', '3', '7', '8', '9':
				state = model.SeatSold
			default:
				hasUnknown = true
				code := string(statusChar)
				if statusChar == 0 {
					code = tok
				}
				if _, exists := unknownSeen[code]; !exists {
					unknownSeen[code] = struct{}{}
					unknownCodes = append(unknownCodes, code)
				}
			}

			cells = append(cells, model.SeatCell{
				ColumnIndex:   colIdx,
				DisplayNumber: displayNum,
				State:         state,
				IsBestseller:  isBestseller,
			})
		}

		if len(cells) > maxCols {
			maxCols = len(cells)
		}

		meta := areaMap[rowAreaID]
		price := lookupAreaPrice(areaPrices, meta.CatCode, meta.Label)
		if math.IsNaN(price) || math.IsInf(price, 0) || price < 0 {
			price = 0
		}

		rows = append(rows, model.SeatRow{
			AreaLabel: meta.Label,
			RowLabel:  rowLabel,
			Price:     price,
			Cells:     cells,
		})
	}

	if len(rows) == 0 {
		return nil, fmt.Errorf("bms strData decoded 0 real rows")
	}

	n := len(rows)
	for i := range rows {
		rows[i].ScreenRowIndex = n - 1 - i
	}

	return &model.NormalizedSeatMap{
		Rows:               rows,
		MaxColumns:         maxCols,
		HasUnknownStatuses: hasUnknown,
		UnknownStatusCodes: unknownCodes,
		FetchedAtMs:        fetchedAtMs,
	}, nil
}

func isAllZeroRow(tokens []string, areaMap map[string]areaMeta) bool {
	if len(tokens) == 0 {
		return true
	}
	for _, tok := range tokens {
		_, statusChar, _ := parseSeatToken(tok, areaMap)
		if statusChar != '0' {
			return false
		}
	}
	return true
}

func parseSeatToken(tok string, areaMap map[string]areaMeta) (areaID string, statusChar byte, displayNum string) {
	left := tok
	if plusIdx := strings.IndexByte(tok, '+'); plusIdx >= 0 {
		left = tok[:plusIdx]
		displayNum = tok[plusIdx+1:]
	}

	bestLen := 0
	for k := range areaMap {
		if len(k) > bestLen && len(left) > len(k) && strings.HasPrefix(left, k) {
			bestLen = len(k)
			areaID = k
		}
	}
	if areaID == "" && len(left) >= 2 {
		areaID = left[:1]
	}
	if len(left) > len(areaID) {
		statusChar = left[len(areaID)]
	}
	return areaID, statusChar, displayNum
}

func lookupAreaPrice(areaPrices map[string]float64, catCode, label string) float64 {
	if len(areaPrices) == 0 {
		return 0
	}
	if catCode != "" {
		if p, ok := areaPrices[catCode]; ok {
			return p
		}
	}
	if label != "" {
		if p, ok := areaPrices[label]; ok {
			return p
		}
	}
	return 0
}

type regionsPayload struct {
	BookMyShow struct {
		TopCities   []regionItem `json:"TopCities"`
		OtherCities []regionItem `json:"OtherCities"`
	} `json:"BookMyShow"`
}

type regionItem struct {
	RegionName string `json:"RegionName"`
	RegionSlug string `json:"RegionSlug"`
	RegionCode string `json:"RegionCode"`
}

func ParseDiscoverRegions(rawJSON []byte) ([]model.CityDTO, error) {
	var payload regionsPayload
	if err := json.Unmarshal(rawJSON, &payload); err != nil {
		return nil, fmt.Errorf("bms decode regions: %w", err)
	}

	seen := make(map[string]struct{})
	cities := make([]model.CityDTO, 0, len(payload.BookMyShow.TopCities)+len(payload.BookMyShow.OtherCities))
	appendList := func(items []regionItem) {
		for _, item := range items {
			name := strings.TrimSpace(item.RegionName)
			slug := strings.TrimSpace(item.RegionSlug)
			code := strings.TrimSpace(item.RegionCode)
			if name == "" || slug == "" {
				continue
			}
			key := code + "|" + slug
			if _, ok := seen[key]; ok {
				continue
			}
			seen[key] = struct{}{}
			cities = append(cities, model.CityDTO{
				Name:       name,
				Slug:       slug,
				RegionCode: code,
			})
		}
	}

	appendList(payload.BookMyShow.TopCities)
	appendList(payload.BookMyShow.OtherCities)
	return cities, nil
}

type discoverMoviesPage struct {
	ScrollID string `json:"scrollId"`
	PageID   string `json:"pageId"`
	Listings []struct {
		Cards []struct {
			CTAURL string `json:"ctaUrl"`
			Image  struct {
				URL     string `json:"url"`
				AltText string `json:"altText"`
			} `json:"image"`
			Text []struct {
				Components []struct {
					Text string `json:"text"`
				} `json:"components"`
			} `json:"text"`
			Analytics struct {
				Title     string `json:"title"`
				EventCode string `json:"event_code"`
				Genre     string `json:"genre"`
				Language  string `json:"language"`
			} `json:"analytics"`
		} `json:"cards"`
	} `json:"listings"`
}

func ParseDiscoverMovies(pages [][]byte, regionSlug string) ([]model.DiscoveredMovieDTO, string, int, error) {
	seen := make(map[string]struct{})
	var movies []model.DiscoveredMovieDTO
	var lastScrollID string
	lastPageInt := 0
	lastPageFoundCards := false

	for _, rawPage := range pages {
		var p discoverMoviesPage
		if err := json.Unmarshal(rawPage, &p); err != nil {
			return nil, "", 0, fmt.Errorf("bms decode discover movies page: %w", err)
		}
		lastScrollID = strings.TrimSpace(p.ScrollID)
		if p.PageID != "" {
			if n, err := strconv.Atoi(strings.TrimSpace(p.PageID)); err == nil {
				lastPageInt = n
			}
		}

		pageFound := false
		for _, listing := range p.Listings {
			for _, card := range listing.Cards {
				code := strings.TrimSpace(card.Analytics.EventCode)
				if code == "" {
					continue
				}
				pageFound = true
				if _, exists := seen[code]; exists {
					continue
				}
				seen[code] = struct{}{}

				title := strings.TrimSpace(card.Analytics.Title)
				if title == "" && len(card.Text) > 0 && len(card.Text[0].Components) > 0 {
					title = strings.TrimSpace(card.Text[0].Components[0].Text)
				}
				if title == "" {
					title = strings.TrimSpace(card.Image.AltText)
				}

				movies = append(movies, model.DiscoveredMovieDTO{
					Provider:  model.ProviderBMS,
					MovieID:   code,
					Title:     title,
					Language:  strings.TrimSpace(card.Analytics.Language),
					Genre:     strings.TrimSpace(card.Analytics.Genre),
					PosterURL: strings.TrimSpace(card.Image.URL),
					CTAURL:    strings.TrimSpace(card.CTAURL),
				})
			}
		}
		lastPageFoundCards = pageFound
	}

	nextPageID := 0
	if lastScrollID != "" && lastPageFoundCards {
		nextPageID = lastPageInt + 1
	}
	return movies, lastScrollID, nextPageID, nil
}

type showtimesByEventPayload struct {
	ShowDetails []struct {
		Event struct {
			EventTitle  string `json:"EventTitle"`
			ChildEvents []struct {
				EventCode      string `json:"EventCode"`
				EventTitle     string `json:"EventTitle"`
				EventLang      string `json:"EventLang"`
				EventDimension string `json:"EventDimension"`
			} `json:"ChildEvents"`
		} `json:"Event"`
		Venues []struct {
			VenueCode string `json:"VenueCode"`
			VenueName string `json:"VenueName"`
			ShowTimes []struct {
				EventCode    string `json:"EventCode"`
				SessionID    string `json:"SessionId"`
				ShowDateCode string `json:"ShowDateCode"`
				ShowTimeCode string `json:"ShowTimeCode"`
				ShowTime     string `json:"ShowTime"`
				Attributes   string `json:"Attributes"`
				Categories   []struct {
					AreaCatCode string `json:"AreaCatCode"`
					CurPrice    string `json:"CurPrice"`
					PriceDesc   string `json:"PriceDesc"`
				} `json:"Categories"`
			} `json:"ShowTimes"`
		} `json:"Venues"`
	} `json:"ShowDetails"`
	ShowDatesArray []struct {
		DateCode   string `json:"DateCode"`
		IsDisabled bool   `json:"isDisabled"`
	} `json:"ShowDatesArray"`
}

func ParseShowtimesByEvent(rawJSON []byte, city, citySlug, regionCode string) (string, []string, []model.DiscoveredShowtimeDTO, []model.ChildFormatDTO, error) {
	var payload showtimesByEventPayload
	if err := json.Unmarshal(rawJSON, &payload); err != nil {
		return "", nil, nil, nil, fmt.Errorf("bms decode showtimes by event: %w", err)
	}
	if payload.ShowDetails == nil && payload.ShowDatesArray == nil {
		return "", nil, nil, nil, fmt.Errorf("bms showtimes missing ShowDetails")
	}

	dateSeen := make(map[string]struct{}, len(payload.ShowDatesArray))
	dates := make([]string, 0, len(payload.ShowDatesArray))
	for _, d := range payload.ShowDatesArray {
		if d.IsDisabled {
			continue
		}
		if dc := strings.TrimSpace(d.DateCode); dc != "" {
			if _, ok := dateSeen[dc]; !ok {
				dateSeen[dc] = struct{}{}
				dates = append(dates, dc)
			}
		}
	}

	if len(payload.ShowDetails) == 0 {
		return "", dates, []model.DiscoveredShowtimeDTO{}, []model.ChildFormatDTO{}, nil
	}

	detail := payload.ShowDetails[0]
	movieTitle := strings.TrimSpace(detail.Event.EventTitle)

	type childMeta struct {
		Title  string
		Lang   string
		Format string
	}
	children := make(map[string]childMeta, len(detail.Event.ChildEvents))
	formatSeen := make(map[string]struct{}, len(detail.Event.ChildEvents))
	formats := make([]model.ChildFormatDTO, 0, len(detail.Event.ChildEvents))
	var defaultChild childMeta
	var defaultEventCode string
	for i, ce := range detail.Event.ChildEvents {
		code := strings.TrimSpace(ce.EventCode)
		m := childMeta{
			Title:  strings.TrimSpace(ce.EventTitle),
			Lang:   strings.TrimSpace(ce.EventLang),
			Format: strings.TrimSpace(ce.EventDimension),
		}
		if code != "" {
			children[code] = m
			if defaultEventCode == "" {
				defaultEventCode = code
			}
			if _, ok := formatSeen[code]; !ok {
				formatSeen[code] = struct{}{}
				formats = append(formats, model.ChildFormatDTO{
					EventCode: code,
					Language:  m.Lang,
					Format:    m.Format,
					Title:     m.Title,
				})
			}
		}
		if i == 0 {
			defaultChild = m
		}
	}

	showtimes := make([]model.DiscoveredShowtimeDTO, 0)
	for _, venue := range detail.Venues {
		venueCode := strings.TrimSpace(venue.VenueCode)
		venueName := strings.TrimSpace(venue.VenueName)
		for _, st := range venue.ShowTimes {
			dateCode := strings.TrimSpace(st.ShowDateCode)
			timeCode := strings.TrimSpace(st.ShowTimeCode)
			showTimeMs, showDate, err := parseBMSDateTime(dateCode, timeCode)
			if err != nil {
				continue
			}

			evCode := strings.TrimSpace(st.EventCode)
			if evCode == "" {
				evCode = defaultEventCode
			}
			cm := children[evCode]
			if cm.Title == "" {
				cm = defaultChild
			}
			title := movieTitle
			if title == "" {
				title = cm.Title
			}

			areaPrices := make(map[string]float64, len(st.Categories)*2)
			for _, cat := range st.Categories {
				price, err := strconv.ParseFloat(strings.TrimSpace(cat.CurPrice), 64)
				if err != nil {
					continue
				}
				if code := strings.TrimSpace(cat.AreaCatCode); code != "" {
					areaPrices[code] = price
				}
				if desc := strings.TrimSpace(cat.PriceDesc); desc != "" {
					if _, exists := areaPrices[desc]; !exists {
						areaPrices[desc] = price
					}
				}
			}

			showTimeIST := strings.TrimSpace(st.ShowTime)
			if showTimeIST == "" {
				showTimeIST = model.FormatClockIST(showTimeMs)
			}

			showtimes = append(showtimes, model.DiscoveredShowtimeDTO{
				Provider:    model.ProviderBMS,
				MovieTitle:  title,
				MovieID:     evCode,
				City:        city,
				CitySlug:    citySlug,
				RegionCode:  regionCode,
				VenueName:   venueName,
				VenueCode:   venueCode,
				SessionID:   strings.TrimSpace(st.SessionID),
				ShowTimeMs:  showTimeMs,
				ShowTimeIST: showTimeIST,
				ShowDate:    showDate,
				DateCode:    dateCode,
				Format:      cm.Format,
				Language:    cm.Lang,
				ScreenNote:  strings.TrimSpace(st.Attributes),
				AreaPrices:  areaPrices,
			})
		}
	}

	return movieTitle, dates, showtimes, formats, nil
}

type seatLayoutPrimaryPayload struct {
	Data struct {
		EventData struct {
			EventTitle     string `json:"eventTitle"`
			EventLang      string `json:"eventLang"`
			EventCode      string `json:"eventCode"`
			EventDimension string `json:"eventDimension"`
		} `json:"eventData"`
		Venue struct {
			VenueCode string `json:"venueCode"`
			VenueName string `json:"venueName"`
		} `json:"venue"`
		ShowTimes []struct {
			SessionID    string `json:"sessionId"`
			ShowDateCode string `json:"showDateCode"`
			ShowTimeCode string `json:"showTimeCode"`
			ShowTime     string `json:"showTime"`
			Attributes   string `json:"attributes"`
			Categories   []struct {
				CurPrice    string `json:"curPrice"`
				AreaCatCode string `json:"areaCatCode"`
				PriceDesc   string `json:"priceDesc"`
			} `json:"categories"`
		} `json:"showTimes"`
	} `json:"data"`
}

func ParseSeatLayoutPrimary(rawJSON []byte, city, citySlug, regionCode string) (string, []string, []model.DiscoveredShowtimeDTO, error) {
	var payload seatLayoutPrimaryPayload
	if err := json.Unmarshal(rawJSON, &payload); err != nil {
		return "", nil, nil, fmt.Errorf("bms decode seatlayout primary: %w", err)
	}

	if strings.TrimSpace(payload.Data.EventData.EventCode) == "" && len(payload.Data.ShowTimes) == 0 {
		return "", nil, nil, fmt.Errorf("bms seatlayout primary missing eventData.eventCode and showTimes")
	}

	ed := payload.Data.EventData
	v := payload.Data.Venue
	movieTitle := strings.TrimSpace(ed.EventTitle)
	eventCode := strings.TrimSpace(ed.EventCode)
	venueCode := strings.TrimSpace(v.VenueCode)
	venueName := strings.TrimSpace(v.VenueName)

	dateSeen := make(map[string]struct{})
	var dates []string
	showtimes := make([]model.DiscoveredShowtimeDTO, 0, len(payload.Data.ShowTimes))

	for _, st := range payload.Data.ShowTimes {
		dateCode := strings.TrimSpace(st.ShowDateCode)
		timeCode := strings.TrimSpace(st.ShowTimeCode)
		showTimeMs, showDate, err := parseBMSDateTime(dateCode, timeCode)
		if err != nil {
			continue
		}

		if _, ok := dateSeen[dateCode]; !ok {
			dateSeen[dateCode] = struct{}{}
			dates = append(dates, dateCode)
		}

		areaPrices := make(map[string]float64, len(st.Categories)*2)
		for _, cat := range st.Categories {
			price, err := strconv.ParseFloat(strings.TrimSpace(cat.CurPrice), 64)
			if err != nil {
				continue
			}
			if code := strings.TrimSpace(cat.AreaCatCode); code != "" {
				areaPrices[code] = price
			}
			if desc := strings.TrimSpace(cat.PriceDesc); desc != "" {
				if _, exists := areaPrices[desc]; !exists {
					areaPrices[desc] = price
				}
			}
		}

		showTimeIST := strings.TrimSpace(st.ShowTime)
		if showTimeIST == "" {
			showTimeIST = model.FormatClockIST(showTimeMs)
		}

		showtimes = append(showtimes, model.DiscoveredShowtimeDTO{
			Provider:    model.ProviderBMS,
			MovieTitle:  movieTitle,
			MovieID:     eventCode,
			City:        city,
			CitySlug:    citySlug,
			RegionCode:  regionCode,
			VenueName:   venueName,
			VenueCode:   venueCode,
			SessionID:   strings.TrimSpace(st.SessionID),
			ShowTimeMs:  showTimeMs,
			ShowTimeIST: showTimeIST,
			ShowDate:    showDate,
			DateCode:    dateCode,
			Format:      strings.TrimSpace(ed.EventDimension),
			Language:    strings.TrimSpace(ed.EventLang),
			ScreenNote:  strings.TrimSpace(st.Attributes),
			AreaPrices:  areaPrices,
		})
	}

	return movieTitle, dates, showtimes, nil
}

func parseBMSDateTime(dateCode, timeCode string) (int64, string, error) {
	if len(dateCode) != 8 || len(timeCode) != 4 {
		return 0, "", fmt.Errorf("invalid BMS date/time codes: %q %q", dateCode, timeCode)
	}
	t, err := time.ParseInLocation("200601021504", dateCode+timeCode, model.ISTLocation())
	if err != nil {
		return 0, "", err
	}
	return t.UnixMilli(), t.Format("2006-01-02"), nil
}
