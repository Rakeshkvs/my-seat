package push

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"golang.org/x/oauth2"

	"myseat/internal/model"
)

func TestNewFCMClientNoopMode(t *testing.T) {
	client, err := NewFCMClient("", func(ctx context.Context) (string, error) {
		return "tok-123", nil
	})
	if err != nil {
		t.Fatalf("NewFCMClient dry-run: %v", err)
	}

	watch := &model.Watch{ID: "w_abc", Rules: model.SeatRules{MinAdjacent: 2}}
	show := &model.TrackedShow{
		ShowID:     "bms:ACAS:40654",
		Provider:   model.ProviderBMS,
		MovieTitle: "ENE Repeat",
		VenueName:  "AAA Cinemas",
		ShowTimeMs: 1795873800000,
	}
	blocks := []model.MatchedBlock{{Key: "GOLD|H|11-12", RowLabel: "H", Seats: []string{"11", "12"}}}

	if err := client.SendSeatAlert(context.Background(), watch, show, blocks); err != nil {
		t.Fatalf("dry-run SendSeatAlert: %v", err)
	}
	if err := client.SendFailureAlert(context.Background(), watch, show, "timeout"); err != nil {
		t.Fatalf("dry-run SendFailureAlert: %v", err)
	}
	if err := client.SendNewShowAlert(context.Background(), &model.ShowtimeWatch{
		ID:         "sw_abc",
		Provider:   model.ProviderDistrict,
		MovieTitle: "Bhogi",
		VenueName:  "AMB Cinemas",
		ShowDate:   "2026-11-28",
	}, []string{"07:30 PM · 2D"}); err != nil {
		t.Fatalf("dry-run SendNewShowAlert: %v", err)
	}
}

func TestFCMHTTPv1SeatAndFailurePayloads(t *testing.T) {
	var capturedAuth string
	var capturedBody map[string]any

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("expected POST, got %s", r.Method)
		}
		capturedAuth = r.Header.Get("Authorization")
		b, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatalf("read request body: %v", err)
		}
		if err := json.Unmarshal(b, &capturedBody); err != nil {
			t.Fatalf("unmarshal request body: %v", err)
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"name":"projects/myseat/messages/1"}`))
	}))
	defer srv.Close()

	client := &FCMClient{
		endpoint:    srv.URL,
		httpClient:  srv.Client(),
		tokenSource: oauth2.StaticTokenSource(&oauth2.Token{AccessToken: "test-oauth-token"}),
		tokenLookup: func(ctx context.Context) (string, error) {
			return "device-fcm-token-xyz", nil
		},
	}

	bmsWatch := &model.Watch{
		ID:    "w_1234",
		Rules: model.SeatRules{MinAdjacent: 2, SkipFrontRows: 2},
	}
	bmsShow := &model.TrackedShow{
		ShowID:     "bms:ACAS:40654",
		Provider:   model.ProviderBMS,
		MovieTitle: "ENE Repeat",
		MovieID:    "ET00506990",
		CitySlug:   "hyderabad",
		VenueName:  "AAA Cinemas: Ameerpet",
		VenueCode:  "ACAS",
		SessionID:  "40654",
		DateCode:   "20261128",
		ShowTimeMs: 1795873800000,
	}
	blocks := []model.MatchedBlock{
		{Key: "GOLD|H|11-12", AreaLabel: "GOLD", RowLabel: "H", Seats: []string{"11", "12"}, SeatCount: 2},
		{Key: "GOLD|J|5-7", AreaLabel: "GOLD", RowLabel: "J", Seats: []string{"5", "6", "7"}, SeatCount: 3},
	}

	if err := client.SendSeatAlert(context.Background(), bmsWatch, bmsShow, blocks); err != nil {
		t.Fatalf("SendSeatAlert BMS: %v", err)
	}
	if capturedAuth != "Bearer test-oauth-token" {
		t.Fatalf("expected Bearer test-oauth-token, got %q", capturedAuth)
	}

	msg, ok := capturedBody["message"].(map[string]any)
	if !ok {
		t.Fatalf("missing message object: %#v", capturedBody)
	}
	if _, hasNotif := msg["notification"]; hasNotif {
		t.Fatalf("payload MUST NOT contain top-level notification block: %#v", msg)
	}
	if msg["token"] != "device-fcm-token-xyz" {
		t.Fatalf("unexpected token: %v", msg["token"])
	}
	android, ok := msg["android"].(map[string]any)
	if !ok || android["priority"] != "high" {
		t.Fatalf("expected android.priority == high, got %#v", msg["android"])
	}

	data := msg["data"].(map[string]any)
	expectedBMS := map[string]string{
		"type":                 "seat_alert",
		"watchId":              "w_1234",
		"provider":             "bms",
		"movieTitle":           "ENE Repeat",
		"venueName":            "AAA Cinemas: Ameerpet",
		"showTimeIst":          model.FormatShowTimeIST(bmsShow.ShowTimeMs),
		"minAdjacent":          "2",
		"blockSummary":         "Row H (11-12), Row J (5-7)",
		"bmsEventCode":         "ET00506990",
		"bmsVenueCode":         "ACAS",
		"bmsSessionId":         "40654",
		"bmsDateCode":          "20261128",
		"districtFrmtId":       "",
		"districtContentId":    "",
		"districtEncSessionId": "",
		"citySlug":             "hyderabad",
	}
	for k, want := range expectedBMS {
		if got, exists := data[k]; !exists || got != want {
			t.Errorf("BMS data[%q]: got %v (exists=%v), want %q", k, got, exists, want)
		}
	}

	// District seat alert
	districtShow := &model.TrackedShow{
		ShowID:       "district:1041684:2323826",
		Provider:     model.ProviderDistrict,
		MovieTitle:   "ENE Repeat",
		MovieID:      "frmt_99",
		ContentID:    "203295",
		EncSessionID: "enc_abc",
		CitySlug:     "hyderabad",
		VenueName:    "AMB Cinemas",
		ShowTimeMs:   1795873800000,
	}
	if err := client.SendSeatAlert(context.Background(), bmsWatch, districtShow, blocks[:1]); err != nil {
		t.Fatalf("SendSeatAlert District: %v", err)
	}
	msg = capturedBody["message"].(map[string]any)
	if _, hasNotif := msg["notification"]; hasNotif {
		t.Fatalf("district payload MUST NOT contain notification block")
	}
	data = msg["data"].(map[string]any)
	if data["districtFrmtId"] != "frmt_99" || data["districtContentId"] != "203295" || data["districtEncSessionId"] != "enc_abc" {
		t.Fatalf("unexpected district handoff data: %#v", data)
	}

	// Failure alert
	if err := client.SendFailureAlert(context.Background(), bmsWatch, bmsShow, "HTTP 429 cooldown"); err != nil {
		t.Fatalf("SendFailureAlert: %v", err)
	}
	msg = capturedBody["message"].(map[string]any)
	if _, hasNotif := msg["notification"]; hasNotif {
		t.Fatalf("failure payload MUST NOT contain notification block")
	}
	android = msg["android"].(map[string]any)
	if android["priority"] != "high" {
		t.Fatalf("expected android.priority == high on failure alert")
	}
	data = msg["data"].(map[string]any)
	expectedFail := map[string]string{
		"type":        "watch_failed",
		"watchId":     "w_1234",
		"provider":    "bms",
		"movieTitle":  "ENE Repeat",
		"venueName":   "AAA Cinemas: Ameerpet",
		"showTimeIst": model.FormatShowTimeIST(bmsShow.ShowTimeMs),
		"error":       "HTTP 429 cooldown",
	}
	for k, want := range expectedFail {
		if got, exists := data[k]; !exists || got != want {
			t.Errorf("failure data[%q]: got %v (exists=%v), want %q", k, got, exists, want)
		}
	}

	// New show alert
	sw := &model.ShowtimeWatch{
		ID:         "sw_999",
		Provider:   model.ProviderDistrict,
		MovieTitle: "Bhogi",
		MovieID:    "Sv5grplFiK",
		ContentID:  "196977",
		City:       "Hyderabad",
		CitySlug:   "hyderabad",
		VenueCode:  "1041684",
		VenueName:  "AMB Cinemas",
		ShowDate:   "2026-11-28",
	}
	if err := client.SendNewShowAlert(context.Background(), sw, []string{"07:30 PM (2D)", "10:45 PM (3D)"}); err != nil {
		t.Fatalf("SendNewShowAlert: %v", err)
	}
	msg = capturedBody["message"].(map[string]any)
	if _, hasNotif := msg["notification"]; hasNotif {
		t.Fatalf("new_show payload MUST NOT contain notification block")
	}
	android = msg["android"].(map[string]any)
	if android["priority"] != "high" {
		t.Fatalf("expected android.priority == high on new_show alert")
	}
	data = msg["data"].(map[string]any)
	expectedNewShow := map[string]string{
		"type":           "new_show",
		"watchId":        "sw_999",
		"movieTitle":     "Bhogi",
		"venueName":      "AMB Cinemas",
		"showDate":       "2026-11-28",
		"newShowSummary": "07:30 PM (2D), 10:45 PM (3D)",
	}
	for k, want := range expectedNewShow {
		if got, exists := data[k]; !exists || got != want {
			t.Errorf("new_show data[%q]: got %v (exists=%v), want %q", k, got, exists, want)
		}
	}
}

func TestFCMEmptyTokenAndHTTPError(t *testing.T) {
	called := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":{"message":"invalid token"}}`))
	}))
	defer srv.Close()

	watch := &model.Watch{ID: "w_1", Rules: model.SeatRules{MinAdjacent: 1}}
	show := &model.TrackedShow{Provider: model.ProviderBMS, MovieTitle: "Test"}

	clientNoToken := &FCMClient{
		endpoint:    srv.URL,
		httpClient:  srv.Client(),
		tokenLookup: func(ctx context.Context) (string, error) { return "", nil },
	}
	if err := clientNoToken.SendFailureAlert(context.Background(), watch, show, "err"); err != nil {
		t.Fatalf("expected nil when no token registered, got %v", err)
	}
	if called {
		t.Fatalf("expected no HTTP call when token is empty")
	}

	clientErr := &FCMClient{
		endpoint:    srv.URL,
		httpClient:  srv.Client(),
		tokenLookup: func(ctx context.Context) (string, error) { return "tok", nil },
	}
	err := clientErr.SendFailureAlert(context.Background(), watch, show, "err")
	if err == nil || !strings.Contains(err.Error(), "HTTP 400") {
		t.Fatalf("expected HTTP 400 error, got %v", err)
	}
}
