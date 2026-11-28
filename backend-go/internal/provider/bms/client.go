package bms

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"myseat/internal/model"
)

const (
	defaultBaseURL = "https://services-in.bookmyshow.com"
	bmsUserAgent   = "okhttp/4.12.0"
	maxBodyBytes   = 8 << 20
	maxRetryAfter  = 1 * time.Hour
)

type Client struct {
	httpClient     *http.Client
	baseURL        string
	mu             sync.RWMutex
	cookieOverride string
}

func NewClient() *Client {
	jar, _ := cookiejar.New(nil)
	c := &Client{
		baseURL: defaultBaseURL,
	}
	c.httpClient = &http.Client{
		Timeout: 15 * time.Second,
		Jar:     jar,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return fmt.Errorf("stopped after 5 redirects")
			}
			c.mu.RLock()
			base := c.baseURL
			c.mu.RUnlock()
			bu, err := url.Parse(base)
			if err != nil || !strings.EqualFold(bu.Scheme, req.URL.Scheme) || !strings.EqualFold(bu.Host, req.URL.Host) {
				return fmt.Errorf("blocked BMS redirect to disallowed host %q", req.URL.Host)
			}
			return nil
		},
	}
	return c
}

func (c *Client) SetBaseURL(baseURL string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if trimmed == "" {
		c.baseURL = defaultBaseURL
		return
	}
	c.baseURL = trimmed
}

func (c *Client) SetCookieOverride(cookie string) {
	jar, _ := cookiejar.New(nil)
	c.mu.Lock()
	defer c.mu.Unlock()
	c.cookieOverride = strings.TrimSpace(cookie)
	c.httpClient.Jar = jar
}

func (c *Client) HasCookieOverride() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.cookieOverride != ""
}

type seatLayoutEnvelope struct {
	BookMyShow struct {
		BlnSuccess     string          `json:"blnSuccess"`
		IntException   string          `json:"intException"`
		StrException   string          `json:"strException"`
		IntExceptionEx string          `json:"intExceptionEx"`
		StrData        json.RawMessage `json:"strData"`
	} `json:"BookMyShow"`
}

func (c *Client) FetchSeatLayout(ctx context.Context, venueCode, sessionID string, areaPrices map[string]float64) (*model.NormalizedSeatMap, int, time.Duration, bool, error) {
	var bodyBuf bytes.Buffer
	mw := multipart.NewWriter(&bodyBuf)
	fields := [][2]string{
		{"strAppCode", "MOBAND2"},
		{"lngTransactionIdentifier", "0"},
		{"strCommand", "GETSEATLAYOUT"},
		{"strVenueCode", venueCode},
		{"strParam1", sessionID},
		{"strParam2", "WEB"},
		{"strParam3", ""},
		{"strParam4", ""},
		{"strParam5", "Y"},
		{"strParam6", ""},
		{"strParam7", ""},
		{"strParam8", ""},
		{"strParam9", ""},
		{"strParam10", ""},
		{"strFormat", "json"},
	}
	for _, f := range fields {
		if err := mw.WriteField(f[0], f[1]); err != nil {
			return nil, 0, 0, false, fmt.Errorf("bms build multipart field %s: %w", f[0], err)
		}
	}
	if err := mw.Close(); err != nil {
		return nil, 0, 0, false, fmt.Errorf("bms close multipart: %w", err)
	}

	c.mu.RLock()
	baseURL := c.baseURL
	cookie := c.cookieOverride
	c.mu.RUnlock()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/doTrans.aspx", &bodyBuf)
	if err != nil {
		return nil, 0, 0, false, fmt.Errorf("bms build request: %w", err)
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("User-Agent", bmsUserAgent)
	if cookie != "" {
		req.Header.Set("Cookie", cookie)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, 0, 0, false, fmt.Errorf("bms do request: %w", err)
	}
	defer resp.Body.Close()

	rawBody, err := io.ReadAll(io.LimitReader(resp.Body, maxBodyBytes))
	if err != nil {
		return nil, resp.StatusCode, 0, false, fmt.Errorf("bms read response: %w", err)
	}

	var retryAfter time.Duration
	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode == http.StatusServiceUnavailable {
		retryAfter = parseRetryAfter(resp.Header.Get("Retry-After"), time.Now())
	}

	var env seatLayoutEnvelope
	unmarshalErr := json.Unmarshal(rawBody, &env)

	if resp.StatusCode == http.StatusTooManyRequests || (unmarshalErr == nil && env.BookMyShow.IntExceptionEx == "-429") {
		return nil, resp.StatusCode, retryAfter, false, fmt.Errorf("bms rate limited (http=%d code=%s retryAfter=%s)", resp.StatusCode, env.BookMyShow.IntExceptionEx, retryAfter)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, resp.StatusCode, retryAfter, false, fmt.Errorf("bms http status %d", resp.StatusCode)
	}

	if unmarshalErr != nil {
		return nil, resp.StatusCode, 0, false, fmt.Errorf("bms decode json: %w", unmarshalErr)
	}

	if env.BookMyShow.BlnSuccess != "true" {
		if env.BookMyShow.IntExceptionEx == "-1033" {
			return nil, resp.StatusCode, 0, true, fmt.Errorf("bms session expired or invalid (%s): %s", env.BookMyShow.IntExceptionEx, env.BookMyShow.StrException)
		}
		// BMS returns #2 ("sold out") for active sold-out shows; treat as 0 free seats rather than a failure.
		if env.BookMyShow.IntExceptionEx == "2" || strings.Contains(strings.ToLower(env.BookMyShow.StrException), "sold out") {
			return &model.NormalizedSeatMap{
				Rows:               []model.SeatRow{},
				MaxColumns:         0,
				UnknownStatusCodes: []string{},
				FetchedAtMs:        time.Now().UnixMilli(),
			}, http.StatusOK, 0, false, nil
		}
		return nil, resp.StatusCode, 0, false, fmt.Errorf("bms error (%s): %s", env.BookMyShow.IntExceptionEx, env.BookMyShow.StrException)
	}

	var strData string
	if err := json.Unmarshal(env.BookMyShow.StrData, &strData); err != nil {
		return nil, resp.StatusCode, 0, false, fmt.Errorf("bms decode strData: %w", err)
	}

	seatMap, err := ParseSeatLayout(strData, areaPrices, time.Now().UnixMilli())
	if err != nil {
		return nil, resp.StatusCode, 0, false, err
	}
	return seatMap, resp.StatusCode, 0, false, nil
}

func parseRetryAfter(val string, now time.Time) time.Duration {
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
		d := t.Sub(now)
		if d <= 0 {
			return 0
		}
		if d > maxRetryAfter {
			return maxRetryAfter
		}
		return d
	}
	return 0
}
