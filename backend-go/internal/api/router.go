package api

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"myseat/internal/engine"
	"myseat/internal/model"
	"myseat/internal/provider/bms"
	"myseat/internal/provider/district"
	"myseat/internal/store"
)

const (
	maxRequestBodyBytes = 4 << 20
	maxBulkShows        = 500
)

type Server struct {
	store       *store.Store
	scheduler   *engine.Scheduler
	bmsClient   *bms.Client
	distClient  *district.Client
	bearerToken string
	startedAt   time.Time
	bgCtx       context.Context

	mu        sync.RWMutex
	cityCache map[string]model.CityDTO
}

func NewServer(
	st *store.Store,
	sched *engine.Scheduler,
	bmsClient *bms.Client,
	distClient *district.Client,
	bearerToken string,
) *Server {
	return &Server{
		store:       st,
		scheduler:   sched,
		bmsClient:   bmsClient,
		distClient:  distClient,
		bearerToken: bearerToken,
		startedAt:   time.Now(),
		bgCtx:       context.Background(),
		cityCache:   make(map[string]model.CityDTO),
	}
}

func (s *Server) SetBackgroundContext(ctx context.Context) {
	if ctx != nil {
		s.bgCtx = ctx
	}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", s.handleHealth)
	mux.HandleFunc("POST /api/device/token", s.handleDeviceToken)
	mux.HandleFunc("GET /api/state", s.handleState)
	mux.HandleFunc("GET /api/discover/cities", s.handleDiscoverCities)
	mux.HandleFunc("GET /api/discover/movies", s.handleDiscoverMovies)
	mux.HandleFunc("GET /api/discover/cinemas", s.handleDiscoverCinemas)
	mux.HandleFunc("GET /api/discover/showtimes", s.handleDiscoverShowtimes)
	mux.HandleFunc("POST /api/showtime-watches", s.handleCreateShowtimeWatch)
	mux.HandleFunc("DELETE /api/showtime-watches/{id}", s.handleDeleteShowtimeWatch)
	mux.HandleFunc("POST /api/showtime-watches/{id}/check-now", s.handleShowtimeWatchCheckNow)
	mux.HandleFunc("POST /api/bms/parse-regions", s.handleBMSParseRegions)
	mux.HandleFunc("POST /api/bms/parse-movies", s.handleBMSParseMovies)
	mux.HandleFunc("POST /api/bms/parse-showtimes", s.handleBMSParseShowtimes)
	mux.HandleFunc("POST /api/resolve-share", s.handleResolveShare)
	mux.HandleFunc("POST /api/watches/bulk", s.handleWatchesBulk)
	mux.HandleFunc("PATCH /api/watches/{id}", s.handleUpdateWatch)
	mux.HandleFunc("DELETE /api/watches/{id}", s.handleDeleteWatch)
	mux.HandleFunc("POST /api/movies/{groupKey}/stop-all", s.handleStopAllByMovieGroup)
	mux.HandleFunc("GET /api/watches/{id}/seatmap", s.handleWatchSeatMap)
	mux.HandleFunc("POST /api/watches/{id}/check-now", s.handleWatchCheckNow)
	mux.HandleFunc("PUT /api/settings/cookies", s.handleUpdateCookies)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") && !s.authorized(r) {
			w.Header().Set("Connection", "close")
			writeError(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		mux.ServeHTTP(w, r)
	})
}

func (s *Server) authorized(r *http.Request) bool {
	if s.bearerToken == "" {
		return false
	}
	auth := r.Header.Get("Authorization")
	const prefix = "Bearer "
	if len(auth) <= len(prefix) || !strings.EqualFold(auth[:len(prefix)], prefix) {
		return false
	}
	token := auth[len(prefix):]
	return subtle.ConstantTimeCompare([]byte(token), []byte(s.bearerToken)) == 1
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, model.HealthResponse{
		Ok:        true,
		UptimeSec: int64(time.Since(s.startedAt).Seconds()),
	})
}

func (s *Server) handleDeviceToken(w http.ResponseWriter, r *http.Request) {
	var req model.DeviceTokenRequest
	if !decodeJSONBody(w, r, &req) {
		return
	}
	if strings.TrimSpace(req.Token) == "" {
		writeError(w, http.StatusBadRequest, "token is required")
		return
	}
	if err := s.store.UpsertDeviceToken(r.Context(), req.Token); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, model.OkResponse{Ok: true})
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	watches, shows, err := s.store.ListAllWatchesAndShows(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	dtos := make([]model.WatchDTO, 0, len(watches))
	for _, watch := range watches {
		dtos = append(dtos, engine.BuildWatchDTO(watch, shows[watch.ShowID]))
	}

	swList, err := s.store.ListShowtimeWatches(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	swDTOs := make([]model.ShowtimeWatchDTO, 0, len(swList))
	for _, sw := range swList {
		swDTOs = append(swDTOs, engine.BuildShowtimeWatchDTO(sw))
	}

	bmsCookie := s.bmsClient != nil && s.bmsClient.HasCookieOverride()
	distCookie := s.distClient != nil && s.distClient.HasCookieOverride()

	providers := map[string]model.ProviderHealthDTO{
		model.ProviderBMS:      s.scheduler.ProviderHealth(model.ProviderBMS, bmsCookie),
		model.ProviderDistrict: s.scheduler.ProviderHealth(model.ProviderDistrict, distCookie),
	}

	writeJSON(w, http.StatusOK, model.StateResponse{
		ServerTimeMs:    time.Now().UnixMilli(),
		UptimeSec:       int64(time.Since(s.startedAt).Seconds()),
		Watches:         dtos,
		ShowtimeWatches: swDTOs,
		Providers:       providers,
	})
}

func (s *Server) handleDiscoverCities(w http.ResponseWriter, r *http.Request) {
	if prov := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("provider"))); prov != "" && prov != model.ProviderDistrict {
		writeError(w, http.StatusBadRequest, "only district supports server-side city discovery")
		return
	}
	cities, err := s.distClient.FetchCities(r.Context())
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	s.cacheCities(cities)
	if cities == nil {
		cities = []model.CityDTO{}
	}
	writeJSON(w, http.StatusOK, model.DiscoverCitiesResponse{Cities: cities})
}

func (s *Server) handleDiscoverMovies(w http.ResponseWriter, r *http.Request) {
	if prov := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("provider"))); prov != "" && prov != model.ProviderDistrict {
		writeError(w, http.StatusBadRequest, "only district supports server-side movie discovery")
		return
	}
	cityParam := strings.TrimSpace(r.URL.Query().Get("city"))
	if cityParam == "" {
		writeError(w, http.StatusBadRequest, "city is required")
		return
	}

	cityName, _, cityID := s.resolveDistrictCity(r.Context(), cityParam, "", true)
	movies, err := s.distClient.FetchMovies(r.Context(), cityName, cityID)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	if movies == nil {
		movies = []model.DiscoveredMovieDTO{}
	}
	writeJSON(w, http.StatusOK, model.DiscoverMoviesResponse{Movies: movies})
}

func (s *Server) handleDiscoverCinemas(w http.ResponseWriter, r *http.Request) {
	if prov := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("provider"))); prov != "" && prov != model.ProviderDistrict {
		writeError(w, http.StatusBadRequest, "only district supports server-side cinema discovery")
		return
	}
	cityParam := strings.TrimSpace(r.URL.Query().Get("city"))
	if cityParam == "" {
		writeError(w, http.StatusBadRequest, "city is required")
		return
	}

	cityName, _, cityID := s.resolveDistrictCity(r.Context(), cityParam, "", true)
	cinemas, err := s.distClient.FetchCinemas(r.Context(), cityName, cityID)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	if cinemas == nil {
		cinemas = []model.CinemaDTO{}
	}
	writeJSON(w, http.StatusOK, model.DiscoverCinemasResponse{Cinemas: cinemas})
}

func (s *Server) handleDiscoverShowtimes(w http.ResponseWriter, r *http.Request) {
	if prov := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("provider"))); prov != "" && prov != model.ProviderDistrict {
		writeError(w, http.StatusBadRequest, "only district supports server-side showtime discovery")
		return
	}
	q := r.URL.Query()
	cityParam := strings.TrimSpace(q.Get("city"))
	movieID := strings.TrimSpace(q.Get("movieId"))
	date := strings.TrimSpace(q.Get("date"))
	if cityParam == "" || movieID == "" {
		writeError(w, http.StatusBadRequest, "city and movieId are required")
		return
	}

	cityName, citySlug, cityID := s.resolveDistrictCity(r.Context(), cityParam, "", true)
	title, dates, showtimes, err := s.distClient.FetchShowtimes(r.Context(), cityName, citySlug, cityID, movieID, date)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	if dates == nil {
		dates = []string{}
	}
	if showtimes == nil {
		showtimes = []model.DiscoveredShowtimeDTO{}
	}
	writeJSON(w, http.StatusOK, model.DiscoverShowtimesResponse{
		MovieTitle: title,
		Dates:      dates,
		Showtimes:  showtimes,
	})
}

func (s *Server) handleBMSParseRegions(w http.ResponseWriter, r *http.Request) {
	var req model.BMSParseRegionsRequest
	if !decodeJSONBody(w, r, &req) {
		return
	}
	if strings.TrimSpace(req.RawJSON) == "" {
		writeError(w, http.StatusBadRequest, "rawJson is required")
		return
	}
	cities, err := bms.ParseDiscoverRegions([]byte(req.RawJSON))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if cities == nil {
		cities = []model.CityDTO{}
	}
	writeJSON(w, http.StatusOK, model.BMSParseRegionsResponse{Cities: cities})
}

func (s *Server) handleBMSParseMovies(w http.ResponseWriter, r *http.Request) {
	var req model.BMSParseMoviesRequest
	if !decodeJSONBody(w, r, &req) {
		return
	}
	if len(req.Pages) == 0 {
		writeError(w, http.StatusBadRequest, "pages is required")
		return
	}
	pages := make([][]byte, len(req.Pages))
	for i, p := range req.Pages {
		pages[i] = []byte(p)
	}
	movies, nextScrollID, nextPageID, err := bms.ParseDiscoverMovies(pages, req.RegionSlug)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if movies == nil {
		movies = []model.DiscoveredMovieDTO{}
	}
	writeJSON(w, http.StatusOK, model.BMSParseMoviesResponse{
		Movies:       movies,
		NextScrollID: nextScrollID,
		NextPageID:   nextPageID,
	})
}

func (s *Server) handleBMSParseShowtimes(w http.ResponseWriter, r *http.Request) {
	var req model.BMSParseShowtimesRequest
	if !decodeJSONBody(w, r, &req) {
		return
	}
	if strings.TrimSpace(req.RawJSON) == "" {
		writeError(w, http.StatusBadRequest, "rawJson is required")
		return
	}

	var (
		title     string
		dates     []string
		showtimes []model.DiscoveredShowtimeDTO
		formats   []model.ChildFormatDTO
		err       error
	)
	switch strings.ToLower(strings.TrimSpace(req.Kind)) {
	case "byevent":
		title, dates, showtimes, formats, err = bms.ParseShowtimesByEvent([]byte(req.RawJSON), req.City, req.CitySlug, req.RegionCode)
	case "primary":
		title, dates, showtimes, err = bms.ParseSeatLayoutPrimary([]byte(req.RawJSON), req.City, req.CitySlug, req.RegionCode)
	default:
		writeError(w, http.StatusBadRequest, "kind must be 'byevent' or 'primary'")
		return
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if dates == nil {
		dates = []string{}
	}
	if showtimes == nil {
		showtimes = []model.DiscoveredShowtimeDTO{}
	}
	writeJSON(w, http.StatusOK, model.BMSParseShowtimesResponse{
		MovieTitle: title,
		Dates:      dates,
		Showtimes:  showtimes,
		Formats:    formats,
	})
}

func (s *Server) handleResolveShare(w http.ResponseWriter, r *http.Request) {
	var req model.ResolveShareRequest
	if !decodeJSONBody(w, r, &req) {
		return
	}
	rawURL := strings.TrimSpace(req.URL)
	if rawURL == "" {
		writeError(w, http.StatusBadRequest, "url is required")
		return
	}

	parsedShare, err := parseHTTPSURL(rawURL)
	if err != nil {
		writeError(w, http.StatusBadRequest, "unsupported share URL")
		return
	}
	shareHost := strings.ToLower(parsedShare.Hostname())
	switch {
	case district.IsAllowedHost(shareHost):
		kind, _, _, parsedSlug, canonicalURL, err := district.ParseShareURL(rawURL)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}

		citySlugInput := firstNonEmpty(parsedSlug, req.CitySlug)
		hasRaw := strings.TrimSpace(req.RawJSON) != ""
		cityName, citySlug, cityID := s.resolveDistrictCity(r.Context(), req.City, citySlugInput, !hasRaw)

		var rawBytes []byte
		if hasRaw {
			rawBytes = []byte(req.RawJSON)
		} else {
			fetchURL := canonicalURL
			if kind == "movie" {
				fetchURL = district.CanonicalMovieShareURL(canonicalURL, citySlug)
			}
			rawBytes, err = s.distClient.FetchSSRPage(r.Context(), fetchURL)
			if err != nil {
				writeError(w, http.StatusBadGateway, err.Error())
				return
			}
		}

		var (
			title     string
			dates     []string
			showtimes []model.DiscoveredShowtimeDTO
		)
		if kind == "movie" {
			title, dates, showtimes, err = district.ParseMovieSSR(rawBytes, cityName, citySlug, cityID)
		} else {
			title, dates, showtimes, err = district.ParseCinemaSSR(rawBytes, cityName, citySlug, cityID)
		}
		if err != nil {
			status := http.StatusBadGateway
			if hasRaw {
				status = http.StatusBadRequest
			}
			writeError(w, status, err.Error())
			return
		}
		if dates == nil {
			dates = []string{}
		}
		if showtimes == nil {
			showtimes = []model.DiscoveredShowtimeDTO{}
		}
		eventCode := ""
		if kind == "movie" && len(showtimes) > 0 {
			eventCode = showtimes[0].MovieID
		}
		writeJSON(w, http.StatusOK, model.ResolveShareResponse{
			Provider:   model.ProviderDistrict,
			Kind:       kind,
			MovieTitle: title,
			EventCode:  eventCode,
			CitySlug:   firstNonEmpty(parsedSlug, req.CitySlug, citySlug),
			Dates:      dates,
			Showtimes:  showtimes,
		})

	case isBMSHost(shareHost):
		kind, eventCode, venueCode, _, dateCode, parsedSlug, err := bms.ParseShareURL(rawURL)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}

		citySlug := firstNonEmpty(parsedSlug, req.CitySlug)
		resp := model.ResolveShareResponse{
			Provider:  model.ProviderBMS,
			Kind:      kind,
			EventCode: eventCode,
			VenueCode: venueCode,
			DateCode:  dateCode,
			CitySlug:  citySlug,
			Dates:     []string{},
			Showtimes: []model.DiscoveredShowtimeDTO{},
		}

		if strings.TrimSpace(req.RawJSON) != "" {
			rawBytes := []byte(req.RawJSON)
			var title string
			var dates []string
			var showtimes []model.DiscoveredShowtimeDTO
			var parseErr error

			if kind == "show" {
				title, dates, showtimes, parseErr = bms.ParseSeatLayoutPrimary(rawBytes, req.City, citySlug, "")
				if parseErr != nil {
					title, dates, showtimes, _, parseErr = bms.ParseShowtimesByEvent(rawBytes, req.City, citySlug, "")
				}
			} else {
				title, dates, showtimes, _, parseErr = bms.ParseShowtimesByEvent(rawBytes, req.City, citySlug, "")
				if parseErr != nil {
					title, dates, showtimes, parseErr = bms.ParseSeatLayoutPrimary(rawBytes, req.City, citySlug, "")
				}
			}
			if parseErr != nil {
				writeError(w, http.StatusBadRequest, parseErr.Error())
				return
			}
			resp.MovieTitle = title
			if dates != nil {
				resp.Dates = dates
			}
			if showtimes != nil {
				resp.Showtimes = showtimes
			}
		}

		writeJSON(w, http.StatusOK, resp)

	default:
		writeError(w, http.StatusBadRequest, "unsupported share URL")
	}
}

func (s *Server) handleWatchesBulk(w http.ResponseWriter, r *http.Request) {
	var req model.BulkCreateWatchesRequest
	if !decodeJSONBody(w, r, &req) {
		return
	}
	if len(req.Shows) == 0 {
		writeError(w, http.StatusBadRequest, "shows is required")
		return
	}
	if len(req.Shows) > maxBulkShows {
		writeError(w, http.StatusBadRequest, "too many shows in one request")
		return
	}
	for _, sh := range req.Shows {
		if (sh.Provider != model.ProviderBMS && sh.Provider != model.ProviderDistrict) ||
			strings.TrimSpace(sh.VenueCode) == "" ||
			strings.TrimSpace(sh.SessionID) == "" ||
			hasHeaderControlChars(sh.VenueCode) {
			writeError(w, http.StatusBadRequest, "each show must have valid provider, venueCode, and sessionId")
			return
		}
		if sh.ShowTimeMs <= 0 {
			writeError(w, http.StatusBadRequest, "showTimeMs must be > 0")
			return
		}
	}

	watches, shows, err := s.store.CreateWatchesBulk(r.Context(), req.Shows, req.Rules, req.Priority)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	dtos := make([]model.WatchDTO, 0, len(watches))
	for i := range watches {
		dtos = append(dtos, engine.BuildWatchDTO(watches[i], shows[i]))
	}

	if s.scheduler != nil {
		s.scheduler.TriggerTick()
	}

	writeJSON(w, http.StatusOK, model.BulkCreateWatchesResponse{Watches: dtos})
}

func (s *Server) handleUpdateWatch(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		writeError(w, http.StatusBadRequest, "watch id is required")
		return
	}
	var req model.UpdateWatchRequest
	if !decodeJSONBody(w, r, &req) {
		return
	}

	watch, show, err := s.store.UpdateWatch(r.Context(), id, req)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "watch not found")
			return
		}
		if strings.Contains(err.Error(), "invalid watch status") {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, model.UpdateWatchResponse{
		Watch: engine.BuildWatchDTO(watch, show),
	})
}

func (s *Server) handleDeleteWatch(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		writeError(w, http.StatusBadRequest, "watch id is required")
		return
	}
	if err := s.store.DeleteWatch(r.Context(), id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "watch not found")
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, model.OkResponse{Ok: true})
}

func (s *Server) handleStopAllByMovieGroup(w http.ResponseWriter, r *http.Request) {
	groupKey := r.PathValue("groupKey")
	if strings.TrimSpace(groupKey) == "" {
		writeError(w, http.StatusBadRequest, "groupKey is required")
		return
	}

	count, err := s.store.StopAllByMovieGroup(r.Context(), groupKey)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, model.StopAllWatchesResponse{StoppedCount: count})
}

func (s *Server) handleWatchSeatMap(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		writeError(w, http.StatusBadRequest, "watch id is required")
		return
	}
	watch, show, err := s.store.GetWatch(r.Context(), id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "watch not found")
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, model.SeatMapResponse{
		Watch:   engine.BuildWatchDTO(watch, show),
		SeatMap: show.CachedSeatMap,
	})
}

func (s *Server) handleWatchCheckNow(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		writeError(w, http.StatusBadRequest, "watch id is required")
		return
	}
	watch, _, err := s.store.GetWatch(r.Context(), id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "watch not found")
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	seatMap, pollErr := s.scheduler.PollShowNow(r.Context(), watch.ShowID)
	errMsg := ""
	if pollErr != nil {
		errMsg = pollErr.Error()
	}

	watch, show, reloadErr := s.store.GetWatch(r.Context(), id)
	if reloadErr != nil {
		writeError(w, http.StatusInternalServerError, reloadErr.Error())
		return
	}

	writeJSON(w, http.StatusOK, model.CheckNowResponse{
		Watch:   engine.BuildWatchDTO(watch, show),
		SeatMap: seatMap,
		Error:   errMsg,
	})
}

func (s *Server) handleCreateShowtimeWatch(w http.ResponseWriter, r *http.Request) {
	var req model.CreateShowtimeWatchRequest
	if !decodeJSONBody(w, r, &req) {
		return
	}
	provider := strings.ToLower(strings.TrimSpace(req.Provider))
	if provider != model.ProviderDistrict && provider != model.ProviderBMS {
		writeError(w, http.StatusBadRequest, "provider must be 'district' or 'bms'")
		return
	}
	req.Provider = provider
	if strings.TrimSpace(req.MovieTitle) == "" ||
		strings.TrimSpace(req.MovieID) == "" ||
		strings.TrimSpace(req.VenueCode) == "" ||
		strings.TrimSpace(req.ShowDate) == "" {
		writeError(w, http.StatusBadRequest, "movieTitle, movieId, venueCode, and showDate are required")
		return
	}
	if strings.TrimSpace(req.City) != "" && (req.CityID == 0 || strings.TrimSpace(req.CitySlug) == "") {
		name, slug, cid := s.resolveDistrictCity(r.Context(), req.City, req.CitySlug, false)
		if req.City == "" {
			req.City = name
		}
		if strings.TrimSpace(req.CitySlug) == "" {
			req.CitySlug = slug
		}
		if req.CityID == 0 {
			req.CityID = cid
		}
	}

	sw, err := s.store.CreateShowtimeWatch(r.Context(), req)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	if s.scheduler != nil {
		s.scheduler.TriggerTick()
	}

	writeJSON(w, http.StatusOK, model.ShowtimeWatchResponse{
		Watch: engine.BuildShowtimeWatchDTO(sw),
	})
}

func (s *Server) handleDeleteShowtimeWatch(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		writeError(w, http.StatusBadRequest, "showtime watch id is required")
		return
	}
	if err := s.store.DeleteShowtimeWatch(r.Context(), id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "showtime watch not found")
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, model.OkResponse{Ok: true})
}

func (s *Server) handleShowtimeWatchCheckNow(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		writeError(w, http.StatusBadRequest, "showtime watch id is required")
		return
	}
	if _, err := s.store.GetShowtimeWatch(r.Context(), id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "showtime watch not found")
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	_, _ = s.scheduler.PollShowtimeWatchNow(r.Context(), id)

	sw, reloadErr := s.store.GetShowtimeWatch(r.Context(), id)
	if reloadErr != nil {
		writeError(w, http.StatusInternalServerError, reloadErr.Error())
		return
	}

	writeJSON(w, http.StatusOK, model.ShowtimeWatchResponse{
		Watch: engine.BuildShowtimeWatchDTO(sw),
	})
}

func (s *Server) handleUpdateCookies(w http.ResponseWriter, r *http.Request) {
	var req model.UpdateCookiesRequest
	if !decodeJSONBody(w, r, &req) {
		return
	}
	provider := strings.ToLower(strings.TrimSpace(req.Provider))
	if provider != model.ProviderBMS && provider != model.ProviderDistrict {
		writeError(w, http.StatusBadRequest, "provider must be 'bms' or 'district'")
		return
	}
	if hasHeaderControlChars(req.Cookie) {
		writeError(w, http.StatusBadRequest, "cookie contains invalid control characters")
		return
	}

	if err := s.store.SetProviderCookie(r.Context(), provider, req.Cookie); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	if provider == model.ProviderBMS && s.bmsClient != nil {
		s.bmsClient.SetCookieOverride(req.Cookie)
	} else if provider == model.ProviderDistrict && s.distClient != nil {
		s.distClient.SetCookieOverride(req.Cookie)
	}

	writeJSON(w, http.StatusOK, model.OkResponse{Ok: true})
}

func (s *Server) cacheCities(cities []model.CityDTO) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, c := range cities {
		if k := strings.ToLower(strings.TrimSpace(c.Name)); k != "" {
			s.cityCache[k] = c
		}
		if k := strings.ToLower(strings.TrimSpace(c.Slug)); k != "" {
			s.cityCache[k] = c
		}
	}
}

func (s *Server) lookupCachedCity(cityName, citySlug string) (model.CityDTO, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if k := strings.ToLower(strings.TrimSpace(cityName)); k != "" {
		if c, ok := s.cityCache[k]; ok {
			return c, true
		}
	}
	if k := strings.ToLower(strings.TrimSpace(citySlug)); k != "" {
		if c, ok := s.cityCache[k]; ok {
			return c, true
		}
	}
	return model.CityDTO{}, false
}

func (s *Server) resolveDistrictCity(ctx context.Context, cityName, citySlug string, fetchIfMiss bool) (string, string, int) {
	if c, ok := s.lookupCachedCity(cityName, citySlug); ok {
		return c.Name, c.Slug, c.ID
	}
	if fetchIfMiss && s.distClient != nil {
		if cities, err := s.distClient.FetchCities(ctx); err == nil && len(cities) > 0 {
			s.cacheCities(cities)
			if c, ok := s.lookupCachedCity(cityName, citySlug); ok {
				return c.Name, c.Slug, c.ID
			}
		}
	}
	name := strings.TrimSpace(cityName)
	slug := strings.ToLower(strings.TrimSpace(citySlug))
	if slug == "" && name != "" {
		slug = strings.ToLower(strings.ReplaceAll(name, " ", "-"))
	}
	if name == "" {
		name = slug
	}
	return name, slug, 0
}

func decodeJSONBody(w http.ResponseWriter, r *http.Request, dst any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBodyBytes)
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(dst); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			writeError(w, http.StatusRequestEntityTooLarge, "request body too large")
			return false
		}
		if errors.Is(err, io.EOF) {
			writeError(w, http.StatusBadRequest, "empty request body")
			return false
		}
		writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func parseHTTPSURL(raw string) (*url.URL, error) {
	trimmed := strings.TrimSpace(raw)
	if !strings.Contains(trimmed, "://") {
		trimmed = "https://" + trimmed
	}
	u, err := url.Parse(trimmed)
	if err != nil || !strings.EqualFold(u.Scheme, "https") || u.User != nil || u.Hostname() == "" {
		return nil, errors.New("invalid https url")
	}
	return u, nil
}

func isBMSHost(host string) bool {
	h := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(host)), "www.")
	return h == "bookmy.show" || h == "in.bookmyshow.com" || h == "bookmyshow.com"
}

func hasHeaderControlChars(s string) bool {
	return strings.ContainsAny(s, "\r\n\x00")
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if t := strings.TrimSpace(v); t != "" {
			return t
		}
	}
	return ""
}
