package district

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"myseat/internal/model"
)

const (
	defaultAPIBaseURL = "https://api.edition.in"
	defaultWebBaseURL = "https://www.district.in"
	defaultUserAgent  = "okhttp/4.12.0"
	defaultCityID     = 12
	maxRetryAfter     = 1 * time.Hour
)

var nextDataRe = regexp.MustCompile(`(?s)<script[^>]*id=["']__NEXT_DATA__["'][^>]*>(.*?)</script>`)

type Client struct {
	httpClient *http.Client
	apiBaseURL string
	webBaseURL string

	mu             sync.Mutex
	seedMu         sync.Mutex
	cookieOverride string
	guestToken     string
	seeded         bool
}

func NewClient() *Client {
	return NewClientWithURLs(defaultAPIBaseURL, defaultWebBaseURL)
}

func NewClientWithURLs(apiBaseURL, webBaseURL string) *Client {
	jar, _ := cookiejar.New(nil)
	c := &Client{
		apiBaseURL: strings.TrimRight(apiBaseURL, "/"),
		webBaseURL: strings.TrimRight(webBaseURL, "/"),
	}
	c.httpClient = &http.Client{
		Timeout: 15 * time.Second,
		Jar:     jar,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return fmt.Errorf("stopped after 5 redirects")
			}
			if !c.isAllowedTarget(req.URL) {
				return fmt.Errorf("blocked redirect to disallowed host %q", req.URL.Host)
			}
			return nil
		},
	}
	return c
}

func (c *Client) isAllowedTarget(u *url.URL) bool {
	if u == nil {
		return false
	}
	scheme := strings.ToLower(u.Scheme)
	host := strings.ToLower(u.Hostname())
	if scheme == "https" && (IsAllowedHost(host) || host == "api.edition.in") {
		return true
	}
	for _, base := range []string{c.apiBaseURL, c.webBaseURL} {
		if base == "" {
			continue
		}
		if bu, err := url.Parse(base); err == nil &&
			strings.EqualFold(bu.Scheme, u.Scheme) &&
			strings.EqualFold(bu.Host, u.Host) {
			return true
		}
	}
	return false
}

func (c *Client) SetCookieOverride(cookie string) {
	jar, _ := cookiejar.New(nil)
	c.mu.Lock()
	c.cookieOverride = strings.TrimSpace(cookie)
	c.httpClient.Jar = jar
	c.mu.Unlock()
}

func (c *Client) HasCookieOverride() bool {
	c.mu.Lock()
	has := c.cookieOverride != ""
	c.mu.Unlock()
	return has
}

func (c *Client) getGuestToken() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.guestToken == "" {
		c.guestToken = generateGuestToken()
	}
	return c.guestToken
}

func generateGuestToken() string {
	var buf [12]byte
	_, _ = rand.Read(buf[:])
	randInt := binary.BigEndian.Uint32(buf[0:4]) % 1000000
	randHex := binary.BigEndian.Uint64(buf[4:12])
	return fmt.Sprintf("%d_%06d_%016x", time.Now().UnixMilli(), randInt, randHex)
}

func (c *Client) ensureSeeded(ctx context.Context) {
	c.mu.Lock()
	already := c.seeded
	webURL := c.webBaseURL
	c.mu.Unlock()
	if already || webURL == "" {
		return
	}

	c.seedMu.Lock()
	defer c.seedMu.Unlock()

	c.mu.Lock()
	already = c.seeded
	c.mu.Unlock()
	if already {
		return
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, webURL+"/", nil)
	if err == nil {
		req.Header.Set("User-Agent", defaultUserAgent)
		if resp, err := c.httpClient.Do(req); err == nil {
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
			_ = resp.Body.Close()
		}
	}

	c.mu.Lock()
	c.seeded = true
	c.mu.Unlock()
}

func (c *Client) applyAPIHeaders(req *http.Request, cityID int) {
	if cityID <= 0 {
		cityID = defaultCityID
	}
	req.Header.Set("User-Agent", defaultUserAgent)
	req.Header.Set("api_source", "district")
	req.Header.Set("x-app-type", "ed_web")
	req.Header.Set("x-city-id", strconv.Itoa(cityID))
	req.Header.Set("x-guest-token", c.getGuestToken())

	c.mu.Lock()
	cookie := c.cookieOverride
	c.mu.Unlock()
	if cookie != "" {
		req.Header.Set("Cookie", cookie)
	}
}

func (c *Client) doAPIGet(ctx context.Context, fullURL string, cityID int) ([]byte, int, error) {
	c.ensureSeeded(ctx)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fullURL, nil)
	if err != nil {
		return nil, 0, err
	}
	c.applyAPIHeaders(req, cityID)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return nil, resp.StatusCode, err
	}
	if resp.StatusCode != http.StatusOK {
		return body, resp.StatusCode, fmt.Errorf("district API GET %s returned HTTP %d", fullURL, resp.StatusCode)
	}
	return body, resp.StatusCode, nil
}

func (c *Client) FetchCities(ctx context.Context) ([]model.CityDTO, error) {
	body, _, err := c.doAPIGet(ctx, c.apiBaseURL+"/gw/consumer/movies/v3/cities", defaultCityID)
	if err != nil {
		return nil, err
	}
	return ParseCities(body)
}

func (c *Client) FetchMovies(ctx context.Context, cityName string, cityID int) ([]model.DiscoveredMovieDTO, error) {
	u := fmt.Sprintf("%s/gw/consumer/movies/v3/movies?city=%s", c.apiBaseURL, url.QueryEscape(cityName))
	body, _, err := c.doAPIGet(ctx, u, cityID)
	if err != nil {
		return nil, err
	}
	return ParseMovies(body)
}

func (c *Client) FetchCinemas(ctx context.Context, cityName string, cityID int) ([]model.CinemaDTO, error) {
	u := fmt.Sprintf("%s/gw/consumer/movies/v3/cinemas?city=%s", c.apiBaseURL, url.QueryEscape(cityName))
	body, _, err := c.doAPIGet(ctx, u, cityID)
	if err != nil {
		return nil, err
	}
	return ParseCinemas(body)
}

func (c *Client) FetchShowtimes(ctx context.Context, cityName, citySlug string, cityID int, movieFrmtID, date string) (string, []string, []model.DiscoveredShowtimeDTO, error) {
	q := url.Values{}
	q.Set("meta", "1")
	q.Set("reqData", "1")
	q.Set("city", cityName)
	q.Set("movieCode", movieFrmtID)
	if date != "" {
		q.Set("date", date)
	}
	u := fmt.Sprintf("%s/gw/consumer/movies/v3/movie?%s", c.apiBaseURL, q.Encode())
	body, _, err := c.doAPIGet(ctx, u, cityID)
	if err != nil {
		return "", nil, nil, err
	}
	return ParseShowtimesV3(body, cityName, citySlug, cityID)
}

func (c *Client) FetchSSRPage(ctx context.Context, pageURL string) ([]byte, error) {
	u, err := url.Parse(strings.TrimSpace(pageURL))
	if err != nil {
		return nil, fmt.Errorf("invalid District SSR URL: %w", err)
	}
	targetURL := pageURL
	if strings.EqualFold(u.Scheme, "https") && IsAllowedHost(u.Hostname()) && u.User == nil {
		if c.webBaseURL == "" {
			return nil, fmt.Errorf("district webBaseURL is not configured")
		}
		targetURL = c.webBaseURL + u.EscapedPath()
	} else if !c.isAllowedTarget(u) || u.User != nil {
		return nil, fmt.Errorf("disallowed District SSR URL host %q", u.Host)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Linux; Android 15) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Mobile Safari/537.36")
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")

	c.mu.Lock()
	cookie := c.cookieOverride
	c.mu.Unlock()
	if cookie != "" {
		req.Header.Set("Cookie", cookie)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("district SSR GET %s returned HTTP %d", pageURL, resp.StatusCode)
	}

	m := nextDataRe.FindSubmatch(body)
	if len(m) < 2 || len(bytes.TrimSpace(m[1])) == 0 {
		return nil, fmt.Errorf("district SSR page %s missing __NEXT_DATA__", pageURL)
	}
	return bytes.TrimSpace(m[1]), nil
}

type selectSeatRequest struct {
	CinemaID        int            `json:"cinemaId"`
	SessionID       string         `json:"sessionId"`
	ProviderID      int            `json:"providerId"`
	MovieCode       string         `json:"moviecode"`
	MovieFormatCode string         `json:"movieFormatCode"`
	ContentID       string         `json:"contentId"`
	ScreenOnTop     bool           `json:"screenOnTop"`
	CityKey         string         `json:"cityKey"`
	SessionDate     string         `json:"sessionDate"`
	FetchSessions   bool           `json:"fetchSessions"`
	ScreenFormat    string         `json:"screenFormat"`
	Config          map[string]int `json:"config"`
}

func (c *Client) FetchSeatLayout(ctx context.Context, show *model.TrackedShow) (*model.NormalizedSeatMap, int, time.Duration, bool, error) {
	if show == nil {
		return nil, 0, 0, false, fmt.Errorf("nil show")
	}
	c.ensureSeeded(ctx)

	cinemaID, err := strconv.Atoi(strings.TrimSpace(show.VenueCode))
	if err != nil {
		return nil, 0, 0, false, fmt.Errorf("invalid district cinemaId %q: %w", show.VenueCode, err)
	}
	providerID, _ := strconv.Atoi(strings.TrimSpace(show.ProviderID))

	screenFormat := strings.TrimSpace(show.Format)
	if screenFormat == "" {
		screenFormat = "2D"
	}

	payload := selectSeatRequest{
		CinemaID:        cinemaID,
		SessionID:       show.SessionID,
		ProviderID:      providerID,
		MovieCode:       show.MovieCode,
		MovieFormatCode: show.FormatCode,
		ContentID:       show.ContentID,
		ScreenOnTop:     true,
		CityKey:         show.CitySlug,
		SessionDate:     show.ShowDate,
		FetchSessions:   true,
		ScreenFormat:    screenFormat,
		Config:          map[string]int{"socialDistancing": 1},
	}

	reqBytes, err := json.Marshal(payload)
	if err != nil {
		return nil, 0, 0, false, err
	}

	u := c.apiBaseURL + "/gw/consumer/movies/v1/select-seat?version=3&site_id=1&channel=web&child_site_id=1&platform=district"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, bytes.NewReader(reqBytes))
	if err != nil {
		return nil, 0, 0, false, err
	}
	c.applyAPIHeaders(req, show.CityID)
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	req.Header.Set("paytmCinemaId", show.VenueCode)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, 0, 0, false, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return nil, resp.StatusCode, 0, false, err
	}

	if resp.StatusCode == http.StatusPreconditionFailed || isShowEndedMCode(body) {
		return nil, resp.StatusCode, 0, true, nil
	}

	var retryAfter time.Duration
	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode == http.StatusServiceUnavailable {
		retryAfter = parseRetryAfter(resp.Header.Get("Retry-After"))
	}

	if resp.StatusCode != http.StatusOK {
		return nil, resp.StatusCode, retryAfter, false, fmt.Errorf("district select-seat HTTP %d", resp.StatusCode)
	}

	seatMap, err := ParseSeatLayout(body, show.AreaPrices, time.Now().UnixMilli())
	if err != nil {
		return nil, resp.StatusCode, 0, false, err
	}
	return seatMap, resp.StatusCode, 0, false, nil
}

func isShowEndedMCode(body []byte) bool {
	var probe struct {
		MCode string `json:"mCode"`
		Body  struct {
			MCode string `json:"mCode"`
		} `json:"body"`
	}
	if err := json.Unmarshal(stripUTF8BOM(body), &probe); err != nil {
		return false
	}
	return probe.MCode == "OL_BK_UNA" || probe.Body.MCode == "OL_BK_UNA"
}

func parseRetryAfter(val string) time.Duration {
	val = strings.TrimSpace(val)
	if val == "" {
		return 0
	}
	if secs, err := strconv.ParseInt(val, 10, 64); err == nil {
		if secs <= 0 {
			return 0
		}
		maxSecs := int64(maxRetryAfter / time.Second)
		if secs >= maxSecs {
			return maxRetryAfter
		}
		return time.Duration(secs) * time.Second
	}
	if t, err := http.ParseTime(val); err == nil {
		if d := time.Until(t); d > 0 {
			if d > maxRetryAfter {
				return maxRetryAfter
			}
			return d
		}
	}
	return 0
}
