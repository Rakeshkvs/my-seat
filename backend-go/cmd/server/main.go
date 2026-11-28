package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"myseat/internal/api"
	"myseat/internal/engine"
	"myseat/internal/model"
	"myseat/internal/provider/bms"
	"myseat/internal/provider/district"
	"myseat/internal/push"
	"myseat/internal/store"
)

type multiPoller struct {
	bmsClient  *bms.Client
	distClient *district.Client
}

func (p *multiPoller) PollSeats(ctx context.Context, show *model.TrackedShow) engine.PollResult {
	if show == nil {
		return engine.PollResult{Err: fmt.Errorf("nil show")}
	}
	switch show.Provider {
	case model.ProviderBMS:
		sm, status, retryAfter, ended, err := p.bmsClient.FetchSeatLayout(ctx, show.VenueCode, show.SessionID, show.AreaPrices)
		return engine.PollResult{
			SeatMap:    sm,
			HTTPStatus: status,
			RetryAfter: retryAfter,
			ShowEnded:  ended,
			Err:        err,
		}
	case model.ProviderDistrict:
		sm, status, retryAfter, ended, err := p.distClient.FetchSeatLayout(ctx, show)
		return engine.PollResult{
			SeatMap:    sm,
			HTTPStatus: status,
			RetryAfter: retryAfter,
			ShowEnded:  ended,
			Err:        err,
		}
	default:
		return engine.PollResult{Err: fmt.Errorf("unsupported provider %q", show.Provider)}
	}
}

func (p *multiPoller) PollShowtimes(ctx context.Context, sw *model.ShowtimeWatch) ([]model.DiscoveredShowtimeDTO, error) {
	if sw == nil {
		return nil, fmt.Errorf("nil showtime watch")
	}
	if sw.Provider != model.ProviderDistrict {
		return nil, fmt.Errorf("showtime polling not supported for provider %q", sw.Provider)
	}
	_, _, showtimes, err := p.distClient.FetchShowtimes(ctx, sw.City, sw.CitySlug, sw.CityID, sw.MovieID, sw.ShowDate)
	return showtimes, err
}

func main() {
	addr := envOrDefault("MYSEAT_ADDR", "127.0.0.1:8080")
	dbPath := envOrDefault("MYSEAT_DB_PATH", "./myseat.db")
	bearerToken := strings.TrimSpace(os.Getenv("MYSEAT_BEARER_TOKEN"))
	fcmCreds := strings.TrimSpace(os.Getenv("MYSEAT_FCM_CREDENTIALS"))

	if bearerToken == "" {
		log.Fatal("MYSEAT_BEARER_TOKEN is required and must not be empty")
	}

	st, err := store.Open(dbPath)
	if err != nil {
		log.Fatalf("open sqlite store %q: %v", dbPath, err)
	}
	defer func() {
		if err := st.Close(); err != nil {
			log.Printf("close store error: %v", err)
		}
	}()

	if fcmCreds == "" {
		log.Println("WARNING: MYSEAT_FCM_CREDENTIALS not set; FCM push alerts will run in dry-run log mode")
	}
	notifier, err := push.NewFCMClient(fcmCreds, st.GetLatestDeviceToken)
	if err != nil {
		log.Fatalf("init fcm client: %v", err)
	}

	bmsClient := bms.NewClient()
	distClient := district.NewClient()

	initCtx := context.Background()
	if cookie, err := st.GetProviderCookie(initCtx, model.ProviderBMS); err != nil {
		log.Printf("load bms cookie override: %v", err)
	} else if cookie != "" {
		bmsClient.SetCookieOverride(cookie)
		log.Println("restored bms cookie override from sqlite")
	}
	if cookie, err := st.GetProviderCookie(initCtx, model.ProviderDistrict); err != nil {
		log.Printf("load district cookie override: %v", err)
	} else if cookie != "" {
		distClient.SetCookieOverride(cookie)
		log.Println("restored district cookie override from sqlite")
	}

	poller := &multiPoller{
		bmsClient:  bmsClient,
		distClient: distClient,
	}
	sched := engine.NewScheduler(
		st,
		map[string]engine.SeatPoller{
			model.ProviderBMS:      poller,
			model.ProviderDistrict: poller,
		},
		notifier,
		engine.RealClock{},
	)
	sched.SetShowtimePoller(poller)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	schedDone := make(chan struct{})
	go func() {
		defer close(schedDone)
		sched.Start(ctx)
	}()

	apiSrv := api.NewServer(st, sched, bmsClient, distClient, bearerToken)
	apiSrv.SetBackgroundContext(ctx)

	httpSrv := &http.Server{
		Addr:              addr,
		Handler:           apiSrv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		log.Printf("myseat-server listening on %s (db=%s)", addr, dbPath)
		if err := httpSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case err := <-errCh:
		if err != nil {
			log.Fatalf("http server error: %v", err)
		}
	case <-ctx.Done():
		log.Println("shutdown signal received")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := httpSrv.Shutdown(shutdownCtx); err != nil {
		log.Printf("http shutdown error: %v", err)
	}

	select {
	case <-schedDone:
	case <-shutdownCtx.Done():
		log.Println("scheduler shutdown timed out")
	}
}

func envOrDefault(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}
