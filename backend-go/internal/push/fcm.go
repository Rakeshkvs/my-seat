package push

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"

	"myseat/internal/model"
)

const fcmScope = "https://www.googleapis.com/auth/firebase.messaging"

type FCMClient struct {
	dryRun      bool
	endpoint    string
	httpClient  *http.Client
	tokenSource oauth2.TokenSource
	tokenLookup func(ctx context.Context) (string, error)
}

type serviceAccountInfo struct {
	ProjectID string `json:"project_id"`
}

func NewFCMClient(serviceAccountPath string, tokenLookup func(ctx context.Context) (string, error)) (*FCMClient, error) {
	if strings.TrimSpace(serviceAccountPath) == "" {
		return &FCMClient{
			dryRun:      true,
			httpClient:  &http.Client{Timeout: 10 * time.Second},
			tokenLookup: tokenLookup,
		}, nil
	}

	raw, err := os.ReadFile(serviceAccountPath)
	if err != nil {
		return nil, fmt.Errorf("read service account: %w", err)
	}

	var sa serviceAccountInfo
	if err := json.Unmarshal(raw, &sa); err != nil {
		return nil, fmt.Errorf("parse service account: %w", err)
	}
	if strings.TrimSpace(sa.ProjectID) == "" {
		return nil, fmt.Errorf("service account missing project_id")
	}

	oauthCtx := context.WithValue(context.Background(), oauth2.HTTPClient, &http.Client{Timeout: 15 * time.Second})
	creds, err := google.CredentialsFromJSON(oauthCtx, raw, fcmScope)
	if err != nil {
		return nil, fmt.Errorf("load google credentials: %w", err)
	}

	return &FCMClient{
		endpoint:    fmt.Sprintf("https://fcm.googleapis.com/v1/projects/%s/messages:send", sa.ProjectID),
		httpClient:  &http.Client{Timeout: 10 * time.Second},
		tokenSource: creds.TokenSource,
		tokenLookup: tokenLookup,
	}, nil
}

type fcmRequest struct {
	Message fcmMessage `json:"message"`
}

type fcmMessage struct {
	Token   string            `json:"token"`
	Data    map[string]string `json:"data"`
	Android fcmAndroidConfig  `json:"android"`
}

type fcmAndroidConfig struct {
	Priority string `json:"priority"`
}

func (c *FCMClient) SendSeatAlert(ctx context.Context, watch *model.Watch, show *model.TrackedShow, newBlocks []model.MatchedBlock) error {
	if watch == nil || show == nil {
		return fmt.Errorf("watch and show are required")
	}

	showTimeIst := model.FormatShowTimeIST(show.ShowTimeMs)
	if showTimeIst == "" {
		showTimeIst = show.ShowDate
	}

	data := map[string]string{
		"type":                 "seat_alert",
		"watchId":              watch.ID,
		"provider":             show.Provider,
		"movieTitle":           show.MovieTitle,
		"venueName":            show.VenueName,
		"showTimeIst":          showTimeIst,
		"minAdjacent":          strconv.Itoa(watch.Rules.MinAdjacent),
		"blockSummary":         formatBlockSummary(newBlocks),
		"bmsEventCode":         "",
		"bmsVenueCode":         "",
		"bmsSessionId":         "",
		"bmsDateCode":          "",
		"districtFrmtId":       "",
		"districtContentId":    "",
		"districtEncSessionId": "",
		"citySlug":             show.CitySlug,
	}

	switch show.Provider {
	case model.ProviderBMS:
		data["bmsEventCode"] = show.MovieID
		data["bmsVenueCode"] = show.VenueCode
		data["bmsSessionId"] = show.SessionID
		data["bmsDateCode"] = show.DateCode
	case model.ProviderDistrict:
		data["districtFrmtId"] = show.MovieID
		data["districtContentId"] = show.ContentID
		data["districtEncSessionId"] = show.EncSessionID
	}

	return c.sendData(ctx, data)
}

func (c *FCMClient) SendFailureAlert(ctx context.Context, watch *model.Watch, show *model.TrackedShow, errMsg string) error {
	if watch == nil || show == nil {
		return fmt.Errorf("watch and show are required")
	}

	showTimeIst := model.FormatShowTimeIST(show.ShowTimeMs)
	if showTimeIst == "" {
		showTimeIst = show.ShowDate
	}

	data := map[string]string{
		"type":        "watch_failed",
		"watchId":     watch.ID,
		"provider":    show.Provider,
		"movieTitle":  show.MovieTitle,
		"venueName":   show.VenueName,
		"showTimeIst": showTimeIst,
		"error":       errMsg,
	}

	return c.sendData(ctx, data)
}

func (c *FCMClient) SendNewShowAlert(ctx context.Context, sw *model.ShowtimeWatch, addedLabels []string) error {
	if sw == nil {
		return fmt.Errorf("showtime watch is required")
	}

	data := map[string]string{
		"type":           "new_show",
		"watchId":        sw.ID,
		"provider":       sw.Provider,
		"movieTitle":     sw.MovieTitle,
		"movieId":        sw.MovieID,
		"contentId":      sw.ContentID,
		"city":           sw.City,
		"citySlug":       sw.CitySlug,
		"venueCode":      sw.VenueCode,
		"venueName":      sw.VenueName,
		"showDate":       sw.ShowDate,
		"newShowSummary": strings.Join(addedLabels, ", "),
	}

	return c.sendData(ctx, data)
}

func (c *FCMClient) sendData(ctx context.Context, data map[string]string) error {
	if c.dryRun {
		summary := data["blockSummary"]
		if summary == "" {
			summary = data["newShowSummary"]
		}
		log.Printf("[fcm dry-run] type=%s watchId=%s movie=%q summary=%q error=%q",
			data["type"], data["watchId"], data["movieTitle"], summary, data["error"])
		return nil
	}

	if c.tokenLookup == nil {
		log.Printf("[fcm] no token lookup configured; skipping type=%s watchId=%s", data["type"], data["watchId"])
		return nil
	}
	deviceToken, err := c.tokenLookup(ctx)
	if err != nil {
		return fmt.Errorf("lookup device token: %w", err)
	}
	if strings.TrimSpace(deviceToken) == "" {
		log.Printf("[fcm] no registered device token; skipping type=%s watchId=%s", data["type"], data["watchId"])
		return nil
	}

	payload := fcmRequest{
		Message: fcmMessage{
			Token: deviceToken,
			Data:  data,
			Android: fcmAndroidConfig{
				Priority: "high",
			},
		},
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshal fcm payload: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("build fcm request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")

	if c.tokenSource != nil {
		oauthToken, err := c.tokenSource.Token()
		if err != nil {
			return fmt.Errorf("fetch oauth2 token: %w", err)
		}
		req.Header.Set("Authorization", "Bearer "+oauthToken.AccessToken)
	}

	client := c.httpClient
	if client == nil {
		client = http.DefaultClient
	}

	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("send fcm request: %w", err)
	}
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("fcm returned HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(respBody)))
	}
	return nil
}

func formatBlockSummary(blocks []model.MatchedBlock) string {
	if len(blocks) == 0 {
		return ""
	}
	const maxShown = 4
	parts := make([]string, 0, min(len(blocks), maxShown))
	for i, b := range blocks {
		if i >= maxShown {
			break
		}
		var seats string
		switch len(b.Seats) {
		case 0:
			seats = b.Key
		case 1:
			seats = b.Seats[0]
		default:
			seats = b.Seats[0] + "-" + b.Seats[len(b.Seats)-1]
		}
		if b.RowLabel != "" {
			parts = append(parts, fmt.Sprintf("Row %s (%s)", b.RowLabel, seats))
		} else {
			parts = append(parts, seats)
		}
	}
	summary := strings.Join(parts, ", ")
	if len(blocks) > maxShown {
		summary += fmt.Sprintf(" +%d more", len(blocks)-maxShown)
	}
	return summary
}
