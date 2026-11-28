package engine

import (
	"context"
	"fmt"
	"math/rand/v2"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"myseat/internal/model"
)

// PollResult encapsulates the outcome of polling a single showtime.
type PollResult struct {
	SeatMap    *model.NormalizedSeatMap
	HTTPStatus int
	RetryAfter time.Duration
	ShowEnded  bool
	Err        error
}

// SeatPoller fetches and normalizes a seat map for a tracked show.
type SeatPoller interface {
	PollSeats(ctx context.Context, show *model.TrackedShow) PollResult
}

// Notifier delivers seat availability, repeated-failure, and new-showtime alerts.
type Notifier interface {
	SendSeatAlert(ctx context.Context, watch *model.Watch, show *model.TrackedShow, newBlocks []model.MatchedBlock) error
	SendFailureAlert(ctx context.Context, watch *model.Watch, show *model.TrackedShow, errMsg string) error
	SendNewShowAlert(ctx context.Context, sw *model.ShowtimeWatch, addedLabels []string) error
}

// ShowtimeDiscoveryPoller fetches current showtimes for a ShowtimeWatch.
type ShowtimeDiscoveryPoller interface {
	PollShowtimes(ctx context.Context, sw *model.ShowtimeWatch) ([]model.DiscoveredShowtimeDTO, error)
}

// ShowtimeWatchStore abstracts optional persistence for showtime_watches.
type ShowtimeWatchStore interface {
	ListActiveShowtimeWatches(ctx context.Context) ([]*model.ShowtimeWatch, error)
	GetShowtimeWatch(ctx context.Context, id string) (*model.ShowtimeWatch, error)
	UpdateShowtimeWatchState(ctx context.Context, sw *model.ShowtimeWatch) error
}

// SchedulerStore abstracts persistence operations needed by the scheduler.
type SchedulerStore interface {
	ListActiveShowsAndWatches(ctx context.Context) ([]*model.TrackedShow, map[string][]*model.Watch, error)
	GetShow(ctx context.Context, showID string) (*model.TrackedShow, error)
	GetWatchesForShow(ctx context.Context, showID string) ([]*model.Watch, error)
	UpdateShowPollState(ctx context.Context, show *model.TrackedShow) error
	UpdateWatchTrackingState(ctx context.Context, watchID string, baselineCaptured bool, knownFreeKeys, notifiedSeatKeys, lastAlertedBlockKeys []string) error
	EndShowWatches(ctx context.Context, showID string) error
}

// BaseInterval returns the polling cadence based on time remaining until showtime.
func BaseInterval(remaining time.Duration) time.Duration {
	switch {
	case remaining <= 0:
		return 0
	case remaining <= 45*time.Minute:
		return 10 * time.Second
	case remaining <= 3*time.Hour:
		return 45 * time.Second
	case remaining <= 12*time.Hour:
		return 5 * time.Minute
	default:
		return 15 * time.Minute
	}
}

// ComputeNextInterval scales BaseInterval by the throttle multiplier and jitterFactor in [-0.15, +0.15].
func ComputeNextInterval(remaining time.Duration, multiplier float64, jitterFactor float64) time.Duration {
	base := BaseInterval(remaining)
	if base <= 0 {
		return 0
	}
	if multiplier < 1.0 {
		multiplier = 1.0
	}
	if jitterFactor < -0.15 {
		jitterFactor = -0.15
	} else if jitterFactor > 0.15 {
		jitterFactor = 0.15
	}
	d := time.Duration(float64(base) * multiplier * (1.0 + jitterFactor))
	if d < time.Second {
		return time.Second
	}
	return d
}

// Scheduler coordinates adaptive polling, rate limiting, deduplication, and alerts.
type Scheduler struct {
	store          SchedulerStore
	showtimeStore  ShowtimeWatchStore
	pollers        map[string]SeatPoller
	showtimePoller ShowtimeDiscoveryPoller
	notifier       Notifier
	clock          Clock

	bmsBucket    *TokenBucket
	throttles    map[string]*UniformThrottleController
	globalSem    chan struct{}
	providerSems map[string]chan struct{}

	mu       sync.Mutex
	inFlight map[string]chan struct{}
	wg       sync.WaitGroup
	kickCh   chan struct{}

	jitterFn func() float64
}

// NewScheduler constructs a Scheduler with BMS/District throttles and concurrency caps.
func NewScheduler(store SchedulerStore, pollers map[string]SeatPoller, notifier Notifier, clock Clock) *Scheduler {
	if clock == nil {
		clock = RealClock{}
	}
	var swStore ShowtimeWatchStore
	if s, ok := store.(ShowtimeWatchStore); ok {
		swStore = s
	}
	bmsBucket := NewTokenBucket(clock, 18.0, 3.0)
	return &Scheduler{
		store:         store,
		showtimeStore: swStore,
		pollers:       pollers,
		notifier:      notifier,
		clock:         clock,
		bmsBucket:     bmsBucket,
		throttles: map[string]*UniformThrottleController{
			model.ProviderBMS:      NewUniformThrottleController(clock, bmsBucket),
			model.ProviderDistrict: NewUniformThrottleController(clock, nil),
		},
		globalSem: make(chan struct{}, 3),
		providerSems: map[string]chan struct{}{
			model.ProviderBMS:      make(chan struct{}, 2),
			model.ProviderDistrict: make(chan struct{}, 2),
		},
		inFlight: make(map[string]chan struct{}),
		kickCh:   make(chan struct{}, 1),
		jitterFn: func() float64 {
			return (rand.Float64()*2 - 1) * 0.15
		},
	}
}

// SetShowtimePoller configures the optional poller for new-showtime watches.
func (s *Scheduler) SetShowtimePoller(p ShowtimeDiscoveryPoller) {
	s.mu.Lock()
	s.showtimePoller = p
	s.mu.Unlock()
}

// SetShowtimeStore configures the optional store for new-showtime watches.
func (s *Scheduler) SetShowtimeStore(st ShowtimeWatchStore) {
	s.mu.Lock()
	s.showtimeStore = st
	s.mu.Unlock()
}

// TriggerTick requests an immediate scheduler tick without blocking the caller.
func (s *Scheduler) TriggerTick() {
	select {
	case s.kickCh <- struct{}{}:
	default:
	}
}

// Start runs a 2-second ticker loop calling Tick until ctx is cancelled.
func (s *Scheduler) Start(ctx context.Context) {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()

	s.Tick(ctx)
	for {
		select {
		case <-ctx.Done():
			s.wg.Wait()
			return
		case <-ticker.C:
			s.Tick(ctx)
		case <-s.kickCh:
			s.Tick(ctx)
		}
	}
}

// WaitIdle waits for all currently dispatched background poll goroutines to finish.
func (s *Scheduler) WaitIdle() {
	s.wg.Wait()
}

type dueShow struct {
	show     *model.TrackedShow
	priority bool
}

// Tick ends expired shows and dispatches due active shows within semaphore and rate limits.
func (s *Scheduler) Tick(ctx context.Context) {
	if ctx.Err() != nil {
		return
	}
	shows, watchesByShow, err := s.store.ListActiveShowsAndWatches(ctx)
	if err != nil {
		return
	}

	now := s.clock.Now()
	nowMs := now.UnixMilli()

	var due []dueShow
	for _, show := range shows {
		if show.ShowTimeMs <= nowMs {
			_ = s.store.EndShowWatches(ctx, show.ShowID)
			continue
		}
		if show.NextPollMs > nowMs {
			continue
		}
		hasPriority := false
		hasActive := false
		for _, w := range watchesByShow[show.ShowID] {
			if w.Status == model.StatusActive {
				hasActive = true
				if w.Priority {
					hasPriority = true
				}
			}
		}
		if !hasActive {
			continue
		}
		due = append(due, dueShow{show: show, priority: hasPriority})
	}

	sort.Slice(due, func(i, j int) bool {
		if due[i].priority != due[j].priority {
			return due[i].priority
		}
		if due[i].show.NextPollMs != due[j].show.NextPollMs {
			return due[i].show.NextPollMs < due[j].show.NextPollMs
		}
		return due[i].show.ShowID < due[j].show.ShowID
	})

dueLoop:
	for _, item := range due {
		show := item.show
		if th := s.throttles[show.Provider]; th != nil && !th.CanPoll(now) {
			continue
		}

		// Acquire semaphores non-blockingly before consuming a BMS token.
		select {
		case s.globalSem <- struct{}{}:
		default:
			break dueLoop
		}

		pSem := s.providerSems[show.Provider]
		if pSem != nil {
			select {
			case pSem <- struct{}{}:
			default:
				<-s.globalSem
				continue
			}
		}

		doneCh, ok := s.tryStartInFlight(show.ShowID)
		if !ok {
			if pSem != nil {
				<-pSem
			}
			<-s.globalSem
			continue
		}

		if show.Provider == model.ProviderBMS && s.bmsBucket != nil && !s.bmsBucket.TryAcquire() {
			s.finishInFlight(show.ShowID, doneCh)
			if pSem != nil {
				<-pSem
			}
			<-s.globalSem
			continue
		}

		s.wg.Add(1)
		go func(sh *model.TrackedShow, provSem chan struct{}, ch chan struct{}) {
			defer func() {
				s.finishInFlight(sh.ShowID, ch)
				if provSem != nil {
					<-provSem
				}
				<-s.globalSem
				s.wg.Done()
			}()
			_, _ = s.pollAndProcess(ctx, sh)
		}(show, pSem, doneCh)
	}

	s.tickShowtimeWatches(ctx, now)
}

// PollShowNow forces an immediate poll for showID, bypassing NextPollMs.
func (s *Scheduler) PollShowNow(ctx context.Context, showID string) (*model.NormalizedSeatMap, error) {
	var doneCh chan struct{}
	for {
		s.mu.Lock()
		existing, busy := s.inFlight[showID]
		if !busy {
			doneCh = make(chan struct{})
			s.inFlight[showID] = doneCh
			s.mu.Unlock()
			break
		}
		s.mu.Unlock()

		select {
		case <-existing:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	defer s.finishInFlight(showID, doneCh)

	show, err := s.store.GetShow(ctx, showID)
	if err != nil {
		return nil, err
	}
	if show == nil {
		return nil, fmt.Errorf("show %q not found", showID)
	}
	return s.pollAndProcess(ctx, show)
}

func (s *Scheduler) tryStartInFlight(showID string) (chan struct{}, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, busy := s.inFlight[showID]; busy {
		return nil, false
	}
	ch := make(chan struct{})
	s.inFlight[showID] = ch
	return ch, true
}

func (s *Scheduler) finishInFlight(showID string, ch chan struct{}) {
	s.mu.Lock()
	delete(s.inFlight, showID)
	s.mu.Unlock()
	close(ch)
}

func (s *Scheduler) pollAndProcess(ctx context.Context, show *model.TrackedShow) (*model.NormalizedSeatMap, error) {
	poller, ok := s.pollers[show.Provider]
	if !ok || poller == nil {
		return nil, fmt.Errorf("no poller configured for provider %q", show.Provider)
	}

	res := poller.PollSeats(ctx, show)
	now := s.clock.Now()
	nowMs := now.UnixMilli()

	show.LastCheckedMs = nowMs
	show.LastHttpStatus = res.HTTPStatus
	th := s.throttles[show.Provider]

	if res.ShowEnded {
		show.ConsecutiveFailures = 0
		show.FailureAlertSent = false
		show.LastError = ""
		show.NextPollMs = 0
		if err := s.store.UpdateShowPollState(ctx, show); err != nil {
			return nil, err
		}
		if err := s.store.EndShowWatches(ctx, show.ShowID); err != nil {
			return nil, err
		}
		return nil, nil
	}

	if res.Err != nil {
		errMsg := res.Err.Error()
		show.ConsecutiveFailures++
		show.LastError = errMsg
		retryAfter := res.RetryAfter
		if retryAfter > maxCooldownDuration {
			retryAfter = maxCooldownDuration
		}
		if th != nil {
			th.RecordFailure(now, res.HTTPStatus, retryAfter, errMsg)
		}

		backoff := failureBackoff(show.ConsecutiveFailures)
		mult := 1.0
		if th != nil {
			mult = th.Multiplier()
		}
		backoff = time.Duration(float64(backoff) * mult)
		if retryAfter > backoff {
			backoff = retryAfter
		}
		if backoff > maxCooldownDuration {
			backoff = maxCooldownDuration
		}
		show.NextPollMs = now.Add(backoff).UnixMilli()

		if show.ConsecutiveFailures == 4 && !show.FailureAlertSent {
			watches, wErr := s.store.GetWatchesForShow(ctx, show.ShowID)
			if wErr == nil && s.notifier != nil {
				for _, w := range watches {
					if w.Status == model.StatusActive {
						_ = s.notifier.SendFailureAlert(ctx, w, show, errMsg)
					}
				}
			}
			show.FailureAlertSent = true
		}

		_ = s.store.UpdateShowPollState(ctx, show)
		return nil, res.Err
	}

	// Success
	show.ConsecutiveFailures = 0
	show.FailureAlertSent = false
	show.LastError = ""
	show.CachedSeatMap = res.SeatMap

	if th != nil {
		status := res.HTTPStatus
		if status == 0 {
			status = 200
		}
		th.RecordSuccess(now, status)
	}

	remaining := time.Duration(show.ShowTimeMs-nowMs) * time.Millisecond
	if remaining <= 0 {
		show.NextPollMs = 0
		_ = s.store.UpdateShowPollState(ctx, show)
		_ = s.store.EndShowWatches(ctx, show.ShowID)
		return res.SeatMap, nil
	}

	mult := 1.0
	if th != nil {
		mult = th.Multiplier()
	}
	interval := ComputeNextInterval(remaining, mult, s.jitterFn())
	show.NextPollMs = now.Add(interval).UnixMilli()

	if err := s.store.UpdateShowPollState(ctx, show); err != nil {
		return res.SeatMap, err
	}

	watches, err := s.store.GetWatchesForShow(ctx, show.ShowID)
	if err != nil {
		return res.SeatMap, err
	}

	currentFreeKeys := CollectFreeSeatKeys(res.SeatMap)
	for _, w := range watches {
		if w.Status != model.StatusActive {
			continue
		}
		_, blocks, _ := EvaluateRules(res.SeatMap, w.Rules)
		currentBlockKeys := make([]string, len(blocks))
		for i, b := range blocks {
			currentBlockKeys[i] = b.Key
		}

		if !w.BaselineCaptured {
			// First successful poll captures baseline silently with zero alerts.
			_ = s.store.UpdateWatchTrackingState(ctx, w.ID, true, currentFreeKeys, []string{}, currentBlockKeys)
			continue
		}

		alertBlocks, _, updatedNotifiedKeys := DiffNewlyUnblockedBlocks(blocks, currentFreeKeys, w.KnownFreeSeatKeys, w.NotifiedSeatKeys)
		if len(alertBlocks) > 0 && s.notifier != nil {
			if err := s.notifier.SendSeatAlert(ctx, w, show, alertBlocks); err != nil {
				continue
			}
		}
		if !slices.Equal(w.KnownFreeSeatKeys, currentFreeKeys) ||
			!slices.Equal(w.NotifiedSeatKeys, updatedNotifiedKeys) ||
			!slices.Equal(w.LastAlertedBlockKeys, currentBlockKeys) {
			_ = s.store.UpdateWatchTrackingState(ctx, w.ID, true, currentFreeKeys, updatedNotifiedKeys, currentBlockKeys)
		}
	}

	return res.SeatMap, nil
}

func (s *Scheduler) getShowtimeDeps() (ShowtimeWatchStore, ShowtimeDiscoveryPoller) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.showtimeStore, s.showtimePoller
}

func showtimePollInterval(showDate, todayIST, tomorrowIST string) time.Duration {
	if showDate == todayIST || showDate == tomorrowIST {
		return 2 * time.Minute
	}
	return 5 * time.Minute
}

func (s *Scheduler) tickShowtimeWatches(ctx context.Context, now time.Time) {
	swStore, swPoller := s.getShowtimeDeps()
	if swStore == nil || swPoller == nil {
		return
	}

	watches, err := swStore.ListActiveShowtimeWatches(ctx)
	if err != nil {
		return
	}

	nowMs := now.UnixMilli()
	todayIST := now.In(model.ISTLocation()).Format("2006-01-02")

	for _, sw := range watches {
		if sw.ShowDate != "" && sw.ShowDate < todayIST {
			sw.Status = model.StatusEnded
			sw.NextPollMs = 0
			sw.UpdatedAtMs = nowMs
			_ = swStore.UpdateShowtimeWatchState(ctx, sw)
			continue
		}
		if sw.NextPollMs > nowMs {
			continue
		}
		if th := s.throttles[sw.Provider]; th != nil && !th.CanPoll(now) {
			continue
		}

		select {
		case s.globalSem <- struct{}{}:
		default:
			return
		}

		pSem := s.providerSems[sw.Provider]
		if pSem != nil {
			select {
			case pSem <- struct{}{}:
			default:
				<-s.globalSem
				continue
			}
		}

		flightKey := "sw:" + sw.ID
		doneCh, ok := s.tryStartInFlight(flightKey)
		if !ok {
			if pSem != nil {
				<-pSem
			}
			<-s.globalSem
			continue
		}

		if sw.Provider == model.ProviderBMS && s.bmsBucket != nil && !s.bmsBucket.TryAcquire() {
			s.finishInFlight(flightKey, doneCh)
			if pSem != nil {
				<-pSem
			}
			<-s.globalSem
			continue
		}

		s.wg.Add(1)
		go func(watch *model.ShowtimeWatch, provSem chan struct{}, ch chan struct{}, key string) {
			defer func() {
				s.finishInFlight(key, ch)
				if provSem != nil {
					<-provSem
				}
				<-s.globalSem
				s.wg.Done()
			}()
			_, _ = s.pollShowtimeWatch(ctx, watch)
		}(sw, pSem, doneCh, flightKey)
	}
}

// PollShowtimeWatchNow forces an immediate poll for a showtime watch, bypassing NextPollMs.
func (s *Scheduler) PollShowtimeWatchNow(ctx context.Context, id string) (*model.ShowtimeWatch, error) {
	swStore, swPoller := s.getShowtimeDeps()
	if swStore == nil || swPoller == nil {
		return nil, fmt.Errorf("showtime watch polling not configured")
	}

	flightKey := "sw:" + id
	var doneCh chan struct{}
	for {
		s.mu.Lock()
		existing, busy := s.inFlight[flightKey]
		if !busy {
			doneCh = make(chan struct{})
			s.inFlight[flightKey] = doneCh
			s.mu.Unlock()
			break
		}
		s.mu.Unlock()

		select {
		case <-existing:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	defer s.finishInFlight(flightKey, doneCh)

	sw, err := swStore.GetShowtimeWatch(ctx, id)
	if err != nil {
		return nil, err
	}
	if sw == nil {
		return nil, fmt.Errorf("showtime watch %q not found", id)
	}
	return s.pollShowtimeWatch(ctx, sw)
}

func (s *Scheduler) pollShowtimeWatch(ctx context.Context, sw *model.ShowtimeWatch) (*model.ShowtimeWatch, error) {
	swStore, swPoller := s.getShowtimeDeps()
	if swStore == nil || swPoller == nil {
		return nil, fmt.Errorf("showtime watch polling not configured")
	}

	now := s.clock.Now()
	nowMs := now.UnixMilli()
	todayIST := now.In(model.ISTLocation()).Format("2006-01-02")
	tomorrowIST := now.In(model.ISTLocation()).AddDate(0, 0, 1).Format("2006-01-02")

	if sw.ShowDate != "" && sw.ShowDate < todayIST {
		sw.Status = model.StatusEnded
		sw.LastCheckedMs = nowMs
		sw.NextPollMs = 0
		sw.UpdatedAtMs = nowMs
		_ = swStore.UpdateShowtimeWatchState(ctx, sw)
		return sw, nil
	}

	discovered, err := swPoller.PollShowtimes(ctx, sw)
	sw.LastCheckedMs = nowMs
	sw.UpdatedAtMs = nowMs
	interval := showtimePollInterval(sw.ShowDate, todayIST, tomorrowIST)

	if err != nil {
		sw.LastError = err.Error()
		sw.NextPollMs = now.Add(interval).UnixMilli()
		_ = swStore.UpdateShowtimeWatchState(ctx, sw)
		return sw, err
	}
	sw.LastError = ""

	filtered := make([]model.DiscoveredShowtimeDTO, 0, len(discovered))
	for _, sh := range discovered {
		if sw.VenueCode != "*" && sh.VenueCode != sw.VenueCode {
			continue
		}
		if sw.ShowDate != "" && sh.ShowDate != sw.ShowDate {
			continue
		}
		filtered = append(filtered, sh)
	}

	if !sw.BaselineCaptured {
		seen := make(map[string]struct{}, len(filtered))
		knownIDs := make([]string, 0, len(filtered))
		for _, sh := range filtered {
			if sh.SessionID == "" {
				continue
			}
			if _, ok := seen[sh.SessionID]; ok {
				continue
			}
			seen[sh.SessionID] = struct{}{}
			knownIDs = append(knownIDs, sh.SessionID)
		}
		sw.KnownSessionIDs = knownIDs
		sw.BaselineCaptured = true
	} else {
		knownSet := make(map[string]struct{}, len(sw.KnownSessionIDs))
		for _, id := range sw.KnownSessionIDs {
			knownSet[id] = struct{}{}
		}

		var addedIDs []string
		var addedLabels []string
		for _, sh := range filtered {
			if sh.SessionID == "" {
				continue
			}
			if _, ok := knownSet[sh.SessionID]; ok {
				continue
			}
			knownSet[sh.SessionID] = struct{}{}
			addedIDs = append(addedIDs, sh.SessionID)
			addedLabels = append(addedLabels, formatDiscoveredShowLabel(sw.VenueCode, sh))
		}

		if len(addedLabels) > 0 {
			if s.notifier != nil {
				if err := s.notifier.SendNewShowAlert(ctx, sw, addedLabels); err != nil {
					sw.LastError = err.Error()
					sw.NextPollMs = now.Add(interval).UnixMilli()
					_ = swStore.UpdateShowtimeWatchState(ctx, sw)
					return sw, err
				}
			}
			sw.KnownSessionIDs = append(sw.KnownSessionIDs, addedIDs...)
			sw.NewShows = append(sw.NewShows, addedLabels...)
		}
	}

	sw.NextPollMs = now.Add(interval).UnixMilli()
	if err := swStore.UpdateShowtimeWatchState(ctx, sw); err != nil {
		return sw, err
	}
	return sw, nil
}

func formatDiscoveredShowLabel(watchVenueCode string, sh model.DiscoveredShowtimeDTO) string {
	timeLabel := strings.TrimSpace(sh.ShowTimeIST)
	if timeLabel == "" {
		timeLabel = model.FormatClockIST(sh.ShowTimeMs)
	}
	label := timeLabel
	if fmtLabel := strings.TrimSpace(sh.Format); fmtLabel != "" {
		if label != "" {
			label = fmt.Sprintf("%s · %s", label, fmtLabel)
		} else {
			label = fmtLabel
		}
	}
	if watchVenueCode == "*" {
		if venue := strings.TrimSpace(sh.VenueName); venue != "" {
			label = fmt.Sprintf("%s: %s", venue, label)
		}
	}
	return label
}

func failureBackoff(consecutiveFailures int) time.Duration {
	switch {
	case consecutiveFailures <= 1:
		return 15 * time.Second
	case consecutiveFailures == 2:
		return 30 * time.Second
	default:
		return 60 * time.Second
	}
}

// ProviderHealth returns the current anti-block telemetry for provider.
func (s *Scheduler) ProviderHealth(provider string, hasCookie bool) model.ProviderHealthDTO {
	if th := s.throttles[provider]; th != nil {
		return th.Health(provider, hasCookie)
	}
	return model.ProviderHealthDTO{
		Provider:          provider,
		HasCookieOverride: hasCookie,
		RecentStatuses:    []int{},
	}
}

// BuildWatchDTO projects a Watch and its TrackedShow into the API WatchDTO contract.
func BuildWatchDTO(watch *model.Watch, show *model.TrackedShow) model.WatchDTO {
	dto := model.WatchDTO{
		ID:               watch.ID,
		ShowID:           watch.ShowID,
		MovieGroupKey:    watch.MovieGroupKey,
		Rules:            watch.Rules.Normalize(),
		Status:           watch.Status,
		Priority:         watch.Priority,
		MatchedBlocks:    []model.MatchedBlock{},
		BaselineCaptured: watch.BaselineCaptured,
		NotifiedSeatKeys: []string{},
	}

	if show != nil {
		dto.Provider = show.Provider
		dto.MovieTitle = show.MovieTitle
		dto.City = show.City
		dto.CitySlug = show.CitySlug
		dto.VenueName = show.VenueName
		dto.VenueCode = show.VenueCode
		dto.SessionID = show.SessionID
		dto.ShowTimeMs = show.ShowTimeMs
		dto.ShowTimeIST = model.FormatShowTimeIST(show.ShowTimeMs)
		dto.Format = show.Format
		dto.Language = show.Language
		dto.LastCheckedMs = show.LastCheckedMs
		dto.LastHTTPStatus = show.LastHttpStatus
		dto.LastError = show.LastError
		dto.ConsecutiveFailures = show.ConsecutiveFailures

		if show.Provider == model.ProviderBMS {
			dto.Handoff = model.HandoffInfo{
				BMSEventCode: show.MovieID,
				BMSVenueCode: show.VenueCode,
				BMSSessionID: show.SessionID,
				BMSDateCode:  show.DateCode,
			}
		} else if show.Provider == model.ProviderDistrict {
			dto.Handoff = model.HandoffInfo{
				DistrictFrmtID:       show.MovieID,
				DistrictContentID:    show.ContentID,
				DistrictEncSessionID: show.EncSessionID,
			}
		}

		if show.CachedSeatMap != nil {
			freeCount, blocks, _ := EvaluateRules(show.CachedSeatMap, watch.Rules)
			dto.FreeSeatCount = freeCount
			dto.MatchedBlocks = blocks
			dto.HasUnknownStatuses = show.CachedSeatMap.HasUnknownStatuses

			currentFreeSet := make(map[string]struct{})
			for _, k := range CollectFreeSeatKeys(show.CachedSeatMap) {
				currentFreeSet[k] = struct{}{}
			}
			activeNotified := make([]string, 0, len(watch.NotifiedSeatKeys))
			activeNotifiedSet := make(map[string]struct{}, len(watch.NotifiedSeatKeys))
			for _, k := range watch.NotifiedSeatKeys {
				if _, ok := currentFreeSet[k]; ok {
					if _, dup := activeNotifiedSet[k]; !dup {
						activeNotifiedSet[k] = struct{}{}
						activeNotified = append(activeNotified, k)
					}
				}
			}
			dto.NotifiedSeatKeys = activeNotified

			if len(activeNotified) > 0 {
				var notifiedBlocks []model.MatchedBlock
				for _, b := range blocks {
					for _, seat := range b.Seats {
						if _, ok := activeNotifiedSet[model.SeatKey(b.AreaLabel, b.RowLabel, seat)]; ok {
							notifiedBlocks = append(notifiedBlocks, b)
							break
						}
					}
				}
				if len(notifiedBlocks) > 0 {
					dto.MatchSummary = fmt.Sprintf("New: %s · %d open", FormatBlocksShort(notifiedBlocks), freeCount)
				} else {
					dto.MatchSummary = fmt.Sprintf("%d newly unblocked · %d open", len(activeNotified), freeCount)
				}
			} else if !watch.BaselineCaptured {
				dto.MatchSummary = "Capturing baseline..."
			} else if freeCount == 0 {
				dto.MatchSummary = "Sold out · Waiting for drops"
			} else {
				dto.MatchSummary = fmt.Sprintf("%d already open · Waiting for new drops", freeCount)
			}
		} else {
			dto.MatchSummary = "Waiting for first check"
		}
	}

	switch watch.Status {
	case model.StatusEnded:
		dto.DisplayState = model.DisplayEnded
	case model.StatusPaused:
		dto.DisplayState = model.DisplayPaused
	default:
		if show != nil && show.ConsecutiveFailures >= 4 {
			dto.DisplayState = model.DisplayFailed
		} else if show != nil && show.ConsecutiveFailures > 0 {
			dto.DisplayState = model.DisplayRetrying
		} else if len(dto.NotifiedSeatKeys) > 0 {
			dto.DisplayState = model.DisplaySeatsOpen
		} else {
			dto.DisplayState = model.DisplayWatching
		}
	}

	return dto
}

// BuildShowtimeWatchDTO projects a ShowtimeWatch into the API ShowtimeWatchDTO contract.
func BuildShowtimeWatchDTO(sw *model.ShowtimeWatch) model.ShowtimeWatchDTO {
	if sw == nil {
		return model.ShowtimeWatchDTO{NewShows: []string{}}
	}
	newShows := sw.NewShows
	if newShows == nil {
		newShows = []string{}
	}
	return model.ShowtimeWatchDTO{
		ID:                sw.ID,
		Provider:          sw.Provider,
		MovieGroupKey:     sw.MovieGroupKey,
		MovieTitle:        sw.MovieTitle,
		MovieID:           sw.MovieID,
		ContentID:         sw.ContentID,
		City:              sw.City,
		CitySlug:          sw.CitySlug,
		CityID:            sw.CityID,
		VenueCode:         sw.VenueCode,
		VenueName:         sw.VenueName,
		ShowDate:          sw.ShowDate,
		KnownSessionCount: len(sw.KnownSessionIDs),
		NewShows:          newShows,
		Status:            sw.Status,
		LastCheckedMs:     sw.LastCheckedMs,
		LastError:         sw.LastError,
	}
}
