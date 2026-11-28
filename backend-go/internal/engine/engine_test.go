package engine

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"myseat/internal/model"
)

type fakeClock struct {
	mu  sync.Mutex
	now time.Time
}

func newFakeClock(t time.Time) *fakeClock {
	return &fakeClock{now: t}
}

func (f *fakeClock) Now() time.Time {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.now
}

func (f *fakeClock) Advance(d time.Duration) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.now = f.now.Add(d)
}

func TestEvaluateRules(t *testing.T) {
	seatMap := &model.NormalizedSeatMap{
		Rows: []model.SeatRow{
			// ScreenRowIndex 0 & 1 should be skipped when SkipFrontRows=2,
			// yet their FREE seats still count toward freeCount.
			{
				AreaLabel:      "SILVER",
				RowLabel:       "A",
				ScreenRowIndex: 0,
				Price:          150,
				Cells: []model.SeatCell{
					{ColumnIndex: 1, DisplayNumber: "1", State: model.SeatFree},
					{ColumnIndex: 2, DisplayNumber: "2", State: model.SeatFree},
				},
			},
			{
				AreaLabel:      "SILVER",
				RowLabel:       "B",
				ScreenRowIndex: 1,
				Price:          150,
				Cells: []model.SeatCell{
					{ColumnIndex: 1, DisplayNumber: "1", State: model.SeatFree},
				},
			},
			// Row H: unsorted cells, gangway break, column gap break, sold break, bestseller run.
			{
				AreaLabel:      "GOLD",
				RowLabel:       "H",
				ScreenRowIndex: 2,
				Price:          295,
				Cells: []model.SeatCell{
					{ColumnIndex: 12, DisplayNumber: "12", State: model.SeatFree, IsBestseller: true},
					{ColumnIndex: 11, DisplayNumber: "11", State: model.SeatFree},
					// Column gap between 12 and 14 (col 13 missing) -> breaks run!
					{ColumnIndex: 14, DisplayNumber: "14", State: model.SeatFree},
					{ColumnIndex: 15, DisplayNumber: "15", State: model.SeatFree},
					// Gangway at 16 -> breaks run!
					{ColumnIndex: 16, DisplayNumber: "", State: model.SeatGangway},
					{ColumnIndex: 17, DisplayNumber: "17", State: model.SeatFree},
					// Sold at 18 -> breaks run!
					{ColumnIndex: 18, DisplayNumber: "18", State: model.SeatSold},
					{ColumnIndex: 19, DisplayNumber: "19", State: model.SeatFree},
					{ColumnIndex: 20, DisplayNumber: "20", State: model.SeatFree},
				},
			},
		},
	}

	// Default rules: minAdjacent=2, skipFrontRows=2, bestsellerOnly=false
	freeCount, blocks, summary := EvaluateRules(seatMap, model.SeatRules{
		MinAdjacent:    2,
		SkipFrontRows:  2,
		BestsellerOnly: false,
	})
	if freeCount != 10 {
		t.Fatalf("freeCount = %d, want 10", freeCount)
	}
	if len(blocks) != 3 {
		t.Fatalf("len(blocks) = %d, want 3: %+v", len(blocks), blocks)
	}
	if blocks[0].Key != "GOLD|H|11-12" || !blocks[0].HasBestseller || blocks[0].Price != 295 {
		t.Fatalf("unexpected block[0]: %+v", blocks[0])
	}
	if blocks[1].Key != "GOLD|H|14-15" || blocks[1].HasBestseller {
		t.Fatalf("unexpected block[1]: %+v", blocks[1])
	}
	if blocks[2].Key != "GOLD|H|19-20" {
		t.Fatalf("unexpected block[2]: %+v", blocks[2])
	}
	wantSummary := "10 free · Match: Row H (11-12), Row H (14-15), Row H (19-20)"
	if summary != wantSummary {
		t.Fatalf("summary = %q, want %q", summary, wantSummary)
	}

	// BestsellerOnly = true -> only 11-12 remains
	freeCount, blocks, summary = EvaluateRules(seatMap, model.SeatRules{
		MinAdjacent:    2,
		SkipFrontRows:  2,
		BestsellerOnly: true,
	})
	if freeCount != 10 || len(blocks) != 1 || blocks[0].Key != "GOLD|H|11-12" {
		t.Fatalf("bestsellerOnly filter failed: free=%d blocks=%+v", freeCount, blocks)
	}
	if summary != "10 free · Match: Row H (11-12)" {
		t.Fatalf("unexpected bestseller summary: %q", summary)
	}

	// MinAdjacent = 3 -> no blocks match, freeCount still 10
	freeCount, blocks, summary = EvaluateRules(seatMap, model.SeatRules{
		MinAdjacent:    3,
		SkipFrontRows:  2,
		BestsellerOnly: false,
	})
	if freeCount != 10 || len(blocks) != 0 {
		t.Fatalf("minAdjacent=3 expected 0 blocks, got %+v", blocks)
	}
	if summary != "10 free · No matching blocks" {
		t.Fatalf("summary = %q, want %q", summary, "10 free · No matching blocks")
	}

	// Single seat key format "{area}|{row}|{seat}-{seat}"
	singleMap := &model.NormalizedSeatMap{
		Rows: []model.SeatRow{{
			AreaLabel:      "GOLD",
			RowLabel:       "J",
			ScreenRowIndex: 3,
			Cells:          []model.SeatCell{{ColumnIndex: 5, DisplayNumber: "5", State: model.SeatFree}},
		}},
	}
	_, singleBlocks, _ := EvaluateRules(singleMap, model.SeatRules{MinAdjacent: 1, SkipFrontRows: 0})
	if len(singleBlocks) != 1 || singleBlocks[0].Key != "GOLD|J|5-5" {
		t.Fatalf("single seat key = %+v, want GOLD|J|5-5", singleBlocks)
	}

	// Sold out summary
	soldMap := &model.NormalizedSeatMap{
		Rows: []model.SeatRow{{
			AreaLabel: "GOLD",
			RowLabel:  "A",
			Cells:     []model.SeatCell{{ColumnIndex: 1, DisplayNumber: "1", State: model.SeatSold}},
		}},
	}
	freeCount, blocks, summary = EvaluateRules(soldMap, model.SeatRules{MinAdjacent: 2})
	if freeCount != 0 || len(blocks) != 0 || summary != "Sold out" {
		t.Fatalf("sold out failed: free=%d len=%d summary=%q", freeCount, len(blocks), summary)
	}

	// >3 blocks preview truncation
	manyBlocks := []model.MatchedBlock{
		{RowLabel: "H", Seats: []string{"1", "2"}},
		{RowLabel: "J", Seats: []string{"3", "4"}},
		{RowLabel: "K", Seats: []string{"5", "6"}},
		{RowLabel: "L", Seats: []string{"7", "8"}},
		{RowLabel: "M", Seats: []string{"9", "10"}},
	}
	short := FormatBlocksShort(manyBlocks)
	if short != "Row H (1-2), Row J (3-4), Row K (5-6) +2 more" {
		t.Fatalf("FormatBlocksShort = %q", short)
	}
}

func TestDiffNewBlocks(t *testing.T) {
	b1 := model.MatchedBlock{Key: "GOLD|H|11-12"}
	b2 := model.MatchedBlock{Key: "GOLD|J|5-6"}

	// 1. Initial alert
	newBlocks, keys := DiffNewBlocks([]model.MatchedBlock{b1}, nil)
	if len(newBlocks) != 1 || newBlocks[0].Key != b1.Key || len(keys) != 1 || keys[0] != b1.Key {
		t.Fatalf("initial diff failed: new=%+v keys=%v", newBlocks, keys)
	}

	// 2. Steady open block does NOT re-alert
	newBlocks, keys = DiffNewBlocks([]model.MatchedBlock{b1}, keys)
	if len(newBlocks) != 0 || len(keys) != 1 || keys[0] != b1.Key {
		t.Fatalf("steady diff should not re-alert: new=%+v keys=%v", newBlocks, keys)
	}

	// 3. New block opens -> alerts ONLY new block
	newBlocks, keys = DiffNewBlocks([]model.MatchedBlock{b1, b2}, keys)
	if len(newBlocks) != 1 || newBlocks[0].Key != b2.Key || len(keys) != 2 {
		t.Fatalf("new block diff failed: new=%+v keys=%v", newBlocks, keys)
	}

	// 4. b1 sells out -> keys becomes [b2.Key]
	newBlocks, keys = DiffNewBlocks([]model.MatchedBlock{b2}, keys)
	if len(newBlocks) != 0 || len(keys) != 1 || keys[0] != b2.Key {
		t.Fatalf("sold out diff failed: new=%+v keys=%v", newBlocks, keys)
	}

	// 5. b1 reopens -> MUST re-alert!
	newBlocks, keys = DiffNewBlocks([]model.MatchedBlock{b1, b2}, keys)
	if len(newBlocks) != 1 || newBlocks[0].Key != b1.Key || len(keys) != 2 {
		t.Fatalf("reopened block did not re-alert: new=%+v keys=%v", newBlocks, keys)
	}
}

func TestTokenBucket(t *testing.T) {
	clk := newFakeClock(time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC))
	tb := NewTokenBucket(clk, 18.0, 3.0)

	if tb.RateLimitPerMin() != 18 {
		t.Fatalf("RateLimitPerMin = %d, want 18", tb.RateLimitPerMin())
	}

	// Allows burst of 3 immediately
	for i := 0; i < 3; i++ {
		if !tb.TryAcquire() {
			t.Fatalf("expected burst acquire %d to succeed", i)
		}
	}
	if tb.TryAcquire() {
		t.Fatal("expected 4th immediate acquire to fail")
	}
	if tb.TokensRemaining() != 0 {
		t.Fatalf("TokensRemaining = %v, want 0", tb.TokensRemaining())
	}

	// 18/min = 0.3/sec. After 3s -> 0.9 tokens (still < 1).
	clk.Advance(3 * time.Second)
	if tb.TryAcquire() {
		t.Fatal("expected acquire at 0.9 tokens to fail")
	}

	// +1s (total 4s) -> 1.2 tokens -> succeeds, leaving 0.2.
	clk.Advance(1 * time.Second)
	if !tb.TryAcquire() {
		t.Fatal("expected acquire at 1.2 tokens to succeed")
	}
	if tb.TryAcquire() {
		t.Fatal("expected second acquire at 0.2 tokens to fail")
	}

	// After 1 minute -> capped at burst 3.0
	clk.Advance(1 * time.Minute)
	if got := tb.TokensRemaining(); got != 3.0 {
		t.Fatalf("TokensRemaining after 1m = %v, want 3.0", got)
	}
}

func TestUniformThrottleController(t *testing.T) {
	clk := newFakeClock(time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC))
	bucket := NewTokenBucket(clk, 18.0, 3.0)
	ctrl := NewUniformThrottleController(clk, bucket)

	if ctrl.Multiplier() != 1.0 {
		t.Fatalf("initial multiplier = %v, want 1.0", ctrl.Multiplier())
	}

	// Escalate: 1.0 -> 1.5 -> 2.5 -> 4.0 -> 6.0 (capped)
	expected := []float64{1.5, 2.5, 4.0, 6.0, 6.0}
	statuses := []int{429, 403, 503, 0, 429}
	for i, want := range expected {
		var retryAfter time.Duration
		if i == 0 {
			retryAfter = 45 * time.Second
		}
		ctrl.RecordFailure(clk.Now(), statuses[i], retryAfter, "blocked")
		if got := ctrl.Multiplier(); got != want {
			t.Fatalf("step %d multiplier = %v, want %v", i, got, want)
		}
	}

	// Retry-After cooldown check
	if ctrl.CanPoll(clk.Now()) {
		t.Fatal("expected CanPoll=false during Retry-After cooldown")
	}
	health := ctrl.Health(model.ProviderBMS, true)
	if health.CooldownUntilMs == 0 || !health.HasCookieOverride || health.RateLimitPerMin != 18 {
		t.Fatalf("unexpected health DTO: %+v", health)
	}
	if len(health.RecentStatuses) != 5 {
		t.Fatalf("recentStatuses len = %d, want 5", len(health.RecentStatuses))
	}

	clk.Advance(45 * time.Second)
	if !ctrl.CanPoll(clk.Now()) {
		t.Fatal("expected CanPoll=true once Retry-After elapsed")
	}

	// 10-minute clean step-down recovery: 6.0 -> 4.0 -> 2.5 -> 1.5 -> 1.0
	ctrl.RecordSuccess(clk.Now(), 200) // starts cleanSince
	clk.Advance(9 * time.Minute)
	ctrl.RecordSuccess(clk.Now(), 200)
	if ctrl.Multiplier() != 6.0 {
		t.Fatalf("stepped down too early at 9m: %v", ctrl.Multiplier())
	}

	for _, want := range []float64{4.0, 2.5, 1.5, 1.0, 1.0} {
		clk.Advance(10 * time.Minute)
		ctrl.RecordSuccess(clk.Now(), 200)
		if got := ctrl.Multiplier(); got != want {
			t.Fatalf("recovery multiplier = %v, want %v", got, want)
		}
	}
}

// --- Fake store, poller, notifier for Scheduler tests ---

type memStore struct {
	mu              sync.Mutex
	shows           map[string]*model.TrackedShow
	watches         map[string]*model.Watch
	showtimeWatches map[string]*model.ShowtimeWatch
	ended           map[string]bool
}

func newMemStore() *memStore {
	return &memStore{
		shows:           make(map[string]*model.TrackedShow),
		watches:         make(map[string]*model.Watch),
		showtimeWatches: make(map[string]*model.ShowtimeWatch),
		ended:           make(map[string]bool),
	}
}

func (s *memStore) addShowAndWatch(show *model.TrackedShow, watch *model.Watch) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.shows[show.ShowID] = show
	s.watches[watch.ID] = watch
}

func (s *memStore) addShowtimeWatch(sw *model.ShowtimeWatch) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.showtimeWatches[sw.ID] = sw
}

func cloneWatch(w *model.Watch) *model.Watch {
	cp := *w
	cp.LastAlertedBlockKeys = slices.Clone(w.LastAlertedBlockKeys)
	cp.KnownFreeSeatKeys = slices.Clone(w.KnownFreeSeatKeys)
	cp.NotifiedSeatKeys = slices.Clone(w.NotifiedSeatKeys)
	return &cp
}

func cloneShowtimeWatch(sw *model.ShowtimeWatch) *model.ShowtimeWatch {
	cp := *sw
	cp.KnownSessionIDs = slices.Clone(sw.KnownSessionIDs)
	cp.NewShows = slices.Clone(sw.NewShows)
	return &cp
}

func (s *memStore) ListActiveShowsAndWatches(_ context.Context) ([]*model.TrackedShow, map[string][]*model.Watch, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	byShow := make(map[string][]*model.Watch)
	for _, w := range s.watches {
		if w.Status == model.StatusActive {
			byShow[w.ShowID] = append(byShow[w.ShowID], cloneWatch(w))
		}
	}
	var activeShows []*model.TrackedShow
	for id, sh := range s.shows {
		if len(byShow[id]) > 0 {
			cp := *sh
			activeShows = append(activeShows, &cp)
		}
	}
	return activeShows, byShow, nil
}

func (s *memStore) GetShow(_ context.Context, showID string) (*model.TrackedShow, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sh, ok := s.shows[showID]
	if !ok {
		return nil, nil
	}
	cp := *sh
	return &cp, nil
}

func (s *memStore) GetWatchesForShow(_ context.Context, showID string) ([]*model.Watch, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []*model.Watch
	for _, w := range s.watches {
		if w.ShowID == showID {
			out = append(out, cloneWatch(w))
		}
	}
	return out, nil
}

func (s *memStore) UpdateShowPollState(_ context.Context, show *model.TrackedShow) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cp := *show
	s.shows[show.ShowID] = &cp
	return nil
}

func (s *memStore) UpdateWatchTrackingState(_ context.Context, watchID string, baselineCaptured bool, knownFreeKeys, notifiedSeatKeys, lastAlertedBlockKeys []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if w, ok := s.watches[watchID]; ok {
		w.BaselineCaptured = baselineCaptured
		w.KnownFreeSeatKeys = slices.Clone(knownFreeKeys)
		w.NotifiedSeatKeys = slices.Clone(notifiedSeatKeys)
		w.LastAlertedBlockKeys = slices.Clone(lastAlertedBlockKeys)
	}
	return nil
}

func (s *memStore) ListActiveShowtimeWatches(_ context.Context) ([]*model.ShowtimeWatch, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []*model.ShowtimeWatch
	for _, sw := range s.showtimeWatches {
		if sw.Status == model.StatusActive {
			out = append(out, cloneShowtimeWatch(sw))
		}
	}
	return out, nil
}

func (s *memStore) GetShowtimeWatch(_ context.Context, id string) (*model.ShowtimeWatch, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sw, ok := s.showtimeWatches[id]
	if !ok {
		return nil, fmt.Errorf("not found")
	}
	return cloneShowtimeWatch(sw), nil
}

func (s *memStore) UpdateShowtimeWatchState(_ context.Context, sw *model.ShowtimeWatch) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.showtimeWatches[sw.ID] = cloneShowtimeWatch(sw)
	return nil
}

func (s *memStore) EndShowWatches(_ context.Context, showID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ended[showID] = true
	for _, w := range s.watches {
		if w.ShowID == showID {
			w.Status = model.StatusEnded
		}
	}
	return nil
}

type fakePoller struct {
	mu      sync.Mutex
	fn      func(show *model.TrackedShow) PollResult
	calls   map[string]int
	total   atomic.Int64
	inFlight atomic.Int64
	maxSeen atomic.Int64
}

func newFakePoller(fn func(show *model.TrackedShow) PollResult) *fakePoller {
	return &fakePoller{
		fn:    fn,
		calls: make(map[string]int),
	}
}

func (p *fakePoller) PollSeats(_ context.Context, show *model.TrackedShow) PollResult {
	cur := p.inFlight.Add(1)
	for {
		prev := p.maxSeen.Load()
		if cur <= prev || p.maxSeen.CompareAndSwap(prev, cur) {
			break
		}
	}
	defer p.inFlight.Add(-1)

	p.total.Add(1)
	p.mu.Lock()
	p.calls[show.ShowID]++
	fn := p.fn
	p.mu.Unlock()

	return fn(show)
}

type recordedSeatAlert struct {
	watchID string
	blocks  []model.MatchedBlock
}

type recordedFailureAlert struct {
	watchID string
	errMsg  string
}

type recordedNewShowAlert struct {
	watchID     string
	addedLabels []string
}

type fakeNotifier struct {
	mu            sync.Mutex
	seatAlerts    []recordedSeatAlert
	failureAlert  []recordedFailureAlert
	newShowAlerts []recordedNewShowAlert
}

func (n *fakeNotifier) SendSeatAlert(_ context.Context, w *model.Watch, _ *model.TrackedShow, blocks []model.MatchedBlock) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.seatAlerts = append(n.seatAlerts, recordedSeatAlert{watchID: w.ID, blocks: blocks})
	return nil
}

func (n *fakeNotifier) SendFailureAlert(_ context.Context, w *model.Watch, _ *model.TrackedShow, errMsg string) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.failureAlert = append(n.failureAlert, recordedFailureAlert{watchID: w.ID, errMsg: errMsg})
	return nil
}

func (n *fakeNotifier) SendNewShowAlert(_ context.Context, sw *model.ShowtimeWatch, addedLabels []string) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.newShowAlerts = append(n.newShowAlerts, recordedNewShowAlert{
		watchID:     sw.ID,
		addedLabels: slices.Clone(addedLabels),
	})
	return nil
}

func sampleSeatMapWithPair(rowLabel, d1, d2 string) *model.NormalizedSeatMap {
	return &model.NormalizedSeatMap{
		Rows: []model.SeatRow{{
			AreaLabel:      "GOLD",
			RowLabel:       rowLabel,
			ScreenRowIndex: 3,
			Price:          295,
			Cells: []model.SeatCell{
				{ColumnIndex: 1, DisplayNumber: d1, State: model.SeatFree},
				{ColumnIndex: 2, DisplayNumber: d2, State: model.SeatFree},
			},
		}},
	}
}

func TestSchedulerAutoEndAndSeatAlertsAndFailureThreshold(t *testing.T) {
	start := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	clk := newFakeClock(start)
	store := newMemStore()
	notifier := &fakeNotifier{}

	var mode atomic.Int32 // 0 = baseline H(1-2), 1 = fail 500, 2 = open H(1-3) (new H3), 3 = showEnded, 4 = steady H(1-3)
	poller := newFakePoller(func(sh *model.TrackedShow) PollResult {
		switch mode.Load() {
		case 0:
			return PollResult{SeatMap: sampleSeatMapWithPair("H", "1", "2"), HTTPStatus: 200}
		case 1:
			return PollResult{HTTPStatus: 500, Err: errors.New("upstream 500")}
		case 2, 4:
			return PollResult{SeatMap: &model.NormalizedSeatMap{
				Rows: []model.SeatRow{{
					AreaLabel:      "GOLD",
					RowLabel:       "H",
					ScreenRowIndex: 3,
					Price:          295,
					Cells: []model.SeatCell{
						{ColumnIndex: 1, DisplayNumber: "1", State: model.SeatFree},
						{ColumnIndex: 2, DisplayNumber: "2", State: model.SeatFree},
						{ColumnIndex: 3, DisplayNumber: "3", State: model.SeatFree},
					},
				}},
			}, HTTPStatus: 200}
		default:
			return PollResult{HTTPStatus: 412, ShowEnded: true}
		}
	})

	sched := NewScheduler(store, map[string]SeatPoller{
		model.ProviderDistrict: poller,
		model.ProviderBMS:      poller,
	}, notifier, clk)
	sched.jitterFn = func() float64 { return 0 }

	// Show 1: already at T-0 -> auto-ended on first Tick without polling
	pastShow := &model.TrackedShow{
		ShowID:     "district:C1:S_PAST",
		Provider:   model.ProviderDistrict,
		ShowTimeMs: start.UnixMilli(),
	}
	pastWatch := &model.Watch{
		ID:     "w_past",
		ShowID: pastShow.ShowID,
		Status: model.StatusActive,
		Rules:  model.SeatRules{MinAdjacent: 2},
	}
	store.addShowAndWatch(pastShow, pastWatch)

	// Show 2: 2 hours from now
	activeShow := &model.TrackedShow{
		ShowID:     "district:C1:S_LIVE",
		Provider:   model.ProviderDistrict,
		MovieTitle: "ENE Repeat",
		VenueName:  "AMB",
		ShowTimeMs: start.Add(2 * time.Hour).UnixMilli(),
	}
	activeWatch := &model.Watch{
		ID:     "w_live",
		ShowID: activeShow.ShowID,
		Status: model.StatusActive,
		Rules:  model.SeatRules{MinAdjacent: 2},
	}
	store.addShowAndWatch(activeShow, activeWatch)

	ctx := context.Background()

	// Tick 1: ends pastShow, polls activeShow -> captures baseline SILENTLY (0 seat alerts!)
	sched.Tick(ctx)
	sched.WaitIdle()

	if !store.ended[pastShow.ShowID] || store.watches["w_past"].Status != model.StatusEnded {
		t.Fatalf("expected pastShow to be auto-ended")
	}
	if poller.calls[pastShow.ShowID] != 0 {
		t.Fatalf("pastShow should not have been polled")
	}
	if len(notifier.seatAlerts) != 0 {
		t.Fatalf("seatAlerts on baseline poll = %d, want 0", len(notifier.seatAlerts))
	}
	if !store.watches["w_live"].BaselineCaptured {
		t.Fatal("expected BaselineCaptured = true after first poll")
	}

	// Next poll at 2h remaining -> 45s later. Newly unblocked H3 -> sends 1 seat alert!
	mode.Store(2)
	clk.Advance(45 * time.Second)
	sched.Tick(ctx)
	sched.WaitIdle()
	if len(notifier.seatAlerts) != 1 {
		t.Fatalf("seatAlerts after newly unblocked seat = %d, want 1", len(notifier.seatAlerts))
	}

	// Steady poll with same seats -> NO duplicate alert!
	mode.Store(4)
	clk.Advance(45 * time.Second)
	sched.Tick(ctx)
	sched.WaitIdle()
	if len(notifier.seatAlerts) != 1 {
		t.Fatalf("expected no duplicate seat alert, got %d", len(notifier.seatAlerts))
	}

	// Switch poller to failure mode -> check failures 1, 2, 3, 4, 5
	mode.Store(1)
	for failNum := 1; failNum <= 5; failNum++ {
		clk.Advance(5 * time.Minute)
		sched.Tick(ctx)
		sched.WaitIdle()

		sh, _ := store.GetShow(ctx, activeShow.ShowID)
		if sh.ConsecutiveFailures != failNum {
			t.Fatalf("consecutiveFailures = %d, want %d", sh.ConsecutiveFailures, failNum)
		}
		wantFailAlerts := 0
		if failNum >= 4 {
			wantFailAlerts = 1
		}
		if len(notifier.failureAlert) != wantFailAlerts {
			t.Fatalf("at failure %d: failureAlerts = %d, want %d", failNum, len(notifier.failureAlert), wantFailAlerts)
		}
	}

	// Recover with 200 -> resets ConsecutiveFailures=0 and FailureAlertSent=false
	mode.Store(2)
	clk.Advance(5 * time.Minute)
	sched.Tick(ctx)
	sched.WaitIdle()
	sh, _ := store.GetShow(ctx, activeShow.ShowID)
	if sh.ConsecutiveFailures != 0 || sh.FailureAlertSent {
		t.Fatalf("expected failure state reset after 200: %+v", sh)
	}

	// Verify failure alert can fire again after another 4 consecutive failures
	mode.Store(1)
	for i := 0; i < 4; i++ {
		clk.Advance(5 * time.Minute)
		sched.Tick(ctx)
		sched.WaitIdle()
	}
	if len(notifier.failureAlert) != 2 {
		t.Fatalf("expected second failure alert after reset + 4 failures, got %d", len(notifier.failureAlert))
	}

	// ShowEnded == true transitions cleanly without sending a failure alert
	mode.Store(3)
	clk.Advance(5 * time.Minute)
	sched.Tick(ctx)
	sched.WaitIdle()
	if len(notifier.failureAlert) != 2 {
		t.Fatalf("ShowEnded should not trigger failure alert, got %d", len(notifier.failureAlert))
	}
	if !store.ended[activeShow.ShowID] || store.watches["w_live"].Status != model.StatusEnded {
		t.Fatalf("expected activeShow watches to transition to ENDED on ShowEnded=true")
	}
}

func TestSchedulerBMSTokenBucketAcross10Shows(t *testing.T) {
	start := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	clk := newFakeClock(start)
	store := newMemStore()
	notifier := &fakeNotifier{}
	poller := newFakePoller(func(sh *model.TrackedShow) PollResult {
		return PollResult{
			SeatMap:    &model.NormalizedSeatMap{},
			HTTPStatus: 200,
		}
	})

	sched := NewScheduler(store, map[string]SeatPoller{
		model.ProviderBMS: poller,
	}, notifier, clk)
	sched.jitterFn = func() float64 { return 0 }

	for i := 0; i < 10; i++ {
		showID := fmt.Sprintf("bms:V%d:S%d", i, i)
		store.addShowAndWatch(
			&model.TrackedShow{
				ShowID:     showID,
				Provider:   model.ProviderBMS,
				ShowTimeMs: start.Add(6 * time.Hour).UnixMilli(),
			},
			&model.Watch{
				ID:     fmt.Sprintf("w_%d", i),
				ShowID: showID,
				Status: model.StatusActive,
				Rules:  model.SeatRules{MinAdjacent: 2},
			},
		)
	}

	ctx := context.Background()
	// Run 2 ticks at t=0 (since BMS provider semaphore is 2, Tick 1 dispatches 2, Tick 2 dispatches 1 -> total 3 burst tokens)
	sched.Tick(ctx)
	sched.WaitIdle()
	sched.Tick(ctx)
	sched.WaitIdle()

	if got := poller.total.Load(); got != 3 {
		t.Fatalf("total BMS polls at t=0 = %d, want 3 (burst limit)", got)
	}
	if poller.maxSeen.Load() > 2 {
		t.Fatalf("BMS concurrency exceeded provider cap 2: %d", poller.maxSeen.Load())
	}

	// Ensure unpolled shows were NOT marked as failed
	for i := 0; i < 10; i++ {
		sh, _ := store.GetShow(ctx, fmt.Sprintf("bms:V%d:S%d", i, i))
		if sh.ConsecutiveFailures != 0 {
			t.Fatalf("rate-limited show %s had ConsecutiveFailures=%d", sh.ShowID, sh.ConsecutiveFailures)
		}
	}

	// Advance 10s -> refills 3 more tokens -> next ticks dispatch 3 more (6 total)
	clk.Advance(10 * time.Second)
	sched.Tick(ctx)
	sched.WaitIdle()
	sched.Tick(ctx)
	sched.WaitIdle()
	if got := poller.total.Load(); got != 6 {
		t.Fatalf("total BMS polls after 10s = %d, want 6", got)
	}
}

func TestSchedulerPollShowNowAndBuildWatchDTO(t *testing.T) {
	start := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	clk := newFakeClock(start)
	store := newMemStore()
	notifier := &fakeNotifier{}
	var unblocked atomic.Bool
	poller := newFakePoller(func(sh *model.TrackedShow) PollResult {
		cells := []model.SeatCell{
			{ColumnIndex: 1, DisplayNumber: "7", State: model.SeatFree},
			{ColumnIndex: 2, DisplayNumber: "8", State: model.SeatFree},
		}
		if unblocked.Load() {
			cells = append(cells, model.SeatCell{ColumnIndex: 3, DisplayNumber: "9", State: model.SeatFree})
		}
		return PollResult{
			SeatMap: &model.NormalizedSeatMap{
				Rows: []model.SeatRow{{
					AreaLabel:      "GOLD",
					RowLabel:       "K",
					ScreenRowIndex: 3,
					Price:          295,
					Cells:          cells,
				}},
			},
			HTTPStatus: 200,
		}
	})

	sched := NewScheduler(store, map[string]SeatPoller{
		model.ProviderBMS: poller,
	}, notifier, clk)
	sched.jitterFn = func() float64 { return 0 }

	show := &model.TrackedShow{
		ShowID:     "bms:ACAS:40654",
		Provider:   model.ProviderBMS,
		MovieTitle: "ENE Repeat",
		MovieID:    "ET00506990",
		VenueCode:  "ACAS",
		SessionID:  "40654",
		DateCode:   "20261128",
		ShowTimeMs: start.Add(2 * time.Hour).UnixMilli(),
		NextPollMs: start.Add(1 * time.Hour).UnixMilli(), // Not due yet
	}
	watch := &model.Watch{
		ID:     "w_1",
		ShowID: show.ShowID,
		Status: model.StatusActive,
		Rules:  model.SeatRules{MinAdjacent: 2},
	}
	store.addShowAndWatch(show, watch)

	// First PollShowNow bypasses NextPollMs and captures baseline silently (0 alerts).
	sm, err := sched.PollShowNow(context.Background(), show.ShowID)
	if err != nil || sm == nil {
		t.Fatalf("PollShowNow failed: sm=%v err=%v", sm, err)
	}
	if len(notifier.seatAlerts) != 0 {
		t.Fatalf("expected baseline PollShowNow to send 0 alerts, got %d", len(notifier.seatAlerts))
	}

	updatedShow, _ := store.GetShow(context.Background(), show.ShowID)
	updatedWatch := store.watches["w_1"]
	dto := BuildWatchDTO(updatedWatch, updatedShow)
	if dto.DisplayState != model.DisplayWatching || !dto.BaselineCaptured || len(dto.NotifiedSeatKeys) != 0 {
		t.Fatalf("expected WATCHING baseline DTO, got %+v", dto)
	}
	if dto.MatchSummary != "2 already open · Waiting for new drops" {
		t.Fatalf("MatchSummary = %q", dto.MatchSummary)
	}

	// Second PollShowNow with newly unblocked seat K9 -> triggers 1 alert & SEATS_OPEN.
	unblocked.Store(true)
	_, err = sched.PollShowNow(context.Background(), show.ShowID)
	if err != nil {
		t.Fatalf("second PollShowNow failed: %v", err)
	}
	if len(notifier.seatAlerts) != 1 {
		t.Fatalf("expected 1 seat alert after new seat unblocked, got %d", len(notifier.seatAlerts))
	}

	updatedShow, _ = store.GetShow(context.Background(), show.ShowID)
	updatedWatch = store.watches["w_1"]
	dto = BuildWatchDTO(updatedWatch, updatedShow)
	if dto.DisplayState != model.DisplaySeatsOpen {
		t.Fatalf("DisplayState = %q, want SEATS_OPEN", dto.DisplayState)
	}
	if dto.FreeSeatCount != 3 || len(dto.MatchedBlocks) != 1 || !slices.Equal(dto.NotifiedSeatKeys, []string{"GOLD|K|9"}) {
		t.Fatalf("unexpected DTO match fields: %+v", dto)
	}
	if dto.Handoff.BMSEventCode != "ET00506990" || dto.Handoff.BMSDateCode != "20261128" {
		t.Fatalf("unexpected BMS handoff: %+v", dto.Handoff)
	}
	if dto.ShowTimeIST == "" {
		t.Fatal("expected non-empty ShowTimeIST")
	}

	// ComputeNextInterval bounds check
	if got := ComputeNextInterval(30*time.Minute, 1.5, -0.15); got != 12750*time.Millisecond {
		t.Fatalf("ComputeNextInterval = %v, want 12.75s", got)
	}
	if got := BaseInterval(0); got != 0 {
		t.Fatalf("BaseInterval(0) = %v, want 0", got)
	}
}

func TestSchedulerTriggerTick(t *testing.T) {
	start := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	clk := newFakeClock(start)
	store := newMemStore()
	notifier := &fakeNotifier{}
	polled := make(chan struct{}, 2)
	poller := newFakePoller(func(sh *model.TrackedShow) PollResult {
		select {
		case polled <- struct{}{}:
		default:
		}
		return PollResult{SeatMap: &model.NormalizedSeatMap{}, HTTPStatus: 200}
	})

	sched := NewScheduler(store, map[string]SeatPoller{model.ProviderBMS: poller}, notifier, clk)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		sched.Start(ctx)
	}()

	// Non-blocking when triggered repeatedly even before adding shows.
	sched.TriggerTick()
	sched.TriggerTick()

	store.addShowAndWatch(
		&model.TrackedShow{
			ShowID:     "bms:ACAS:40654",
			Provider:   model.ProviderBMS,
			ShowTimeMs: start.Add(2 * time.Hour).UnixMilli(),
		},
		&model.Watch{
			ID:     "w_kick",
			ShowID: "bms:ACAS:40654",
			Status: model.StatusActive,
			Rules:  model.SeatRules{MinAdjacent: 2},
		},
	)
	sched.TriggerTick()

	select {
	case <-polled:
	case <-time.After(time.Second):
		t.Fatal("expected TriggerTick to wake Scheduler.Start and poll newly added show")
	}

	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Scheduler.Start did not exit after cancel")
	}
}

func makeSeatRowRange(area, row string, screenRow, startCol, endCol int, soldCols map[int]bool) model.SeatRow {
	cells := make([]model.SeatCell, 0, endCol-startCol+1)
	for col := startCol; col <= endCol; col++ {
		state := model.SeatFree
		if soldCols[col] {
			state = model.SeatSold
		}
		cells = append(cells, model.SeatCell{
			ColumnIndex:   col,
			DisplayNumber: fmt.Sprintf("%d", col),
			State:         state,
		})
	}
	return model.SeatRow{
		AreaLabel:      area,
		RowLabel:       row,
		ScreenRowIndex: screenRow,
		Price:          295,
		Cells:          cells,
	}
}

func TestSeatBaseline84OpenSeatsZeroAlerts(t *testing.T) {
	start := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	clk := newFakeClock(start)
	st := newMemStore()
	notifier := &fakeNotifier{}

	// 6 rows x 14 seats = 84 open seats on first poll
	var rows []model.SeatRow
	for i, r := range []string{"G", "H", "J", "K", "L", "M"} {
		rows = append(rows, makeSeatRowRange("GOLD", r, i+2, 1, 14, nil))
	}
	poller := newFakePoller(func(_ *model.TrackedShow) PollResult {
		return PollResult{SeatMap: &model.NormalizedSeatMap{Rows: rows}, HTTPStatus: 200}
	})

	sched := NewScheduler(st, map[string]SeatPoller{model.ProviderDistrict: poller}, notifier, clk)
	sched.jitterFn = func() float64 { return 0 }

	show := &model.TrackedShow{
		ShowID:     "district:100:200",
		Provider:   model.ProviderDistrict,
		MovieTitle: "Test",
		ShowTimeMs: start.Add(2 * time.Hour).UnixMilli(),
	}
	watch := &model.Watch{
		ID:     "w_84",
		ShowID: show.ShowID,
		Status: model.StatusActive,
		Rules:  model.SeatRules{MinAdjacent: 2},
	}
	st.addShowAndWatch(show, watch)

	sched.Tick(context.Background())
	sched.WaitIdle()

	if len(notifier.seatAlerts) != 0 {
		t.Fatalf("expected 0 alerts on first poll with 84 open seats, got %d", len(notifier.seatAlerts))
	}
	gotWatch := st.watches["w_84"]
	if !gotWatch.BaselineCaptured || len(gotWatch.KnownFreeSeatKeys) != 84 || len(gotWatch.NotifiedSeatKeys) != 0 {
		t.Fatalf("unexpected watch baseline state: captured=%v known=%d notified=%d",
			gotWatch.BaselineCaptured, len(gotWatch.KnownFreeSeatKeys), len(gotWatch.NotifiedSeatKeys))
	}
	gotShow, _ := st.GetShow(context.Background(), show.ShowID)
	dto := BuildWatchDTO(gotWatch, gotShow)
	if dto.DisplayState != model.DisplayWatching || dto.MatchSummary != "84 already open · Waiting for new drops" {
		t.Fatalf("unexpected DTO after 84-seat baseline: state=%s summary=%q", dto.DisplayState, dto.MatchSummary)
	}
}

func TestSeatNeighborSoldOutZeroBuzzStorm(t *testing.T) {
	start := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	clk := newFakeClock(start)
	st := newMemStore()
	notifier := &fakeNotifier{}

	var sold7 atomic.Bool
	poller := newFakePoller(func(_ *model.TrackedShow) PollResult {
		sold := map[int]bool{}
		if sold7.Load() {
			sold[7] = true
		}
		return PollResult{
			SeatMap:    &model.NormalizedSeatMap{Rows: []model.SeatRow{makeSeatRowRange("GOLD", "H", 2, 1, 14, sold)}},
			HTTPStatus: 200,
		}
	})

	sched := NewScheduler(st, map[string]SeatPoller{model.ProviderBMS: poller}, notifier, clk)
	sched.jitterFn = func() float64 { return 0 }

	show := &model.TrackedShow{
		ShowID:     "bms:V1:S1",
		Provider:   model.ProviderBMS,
		ShowTimeMs: start.Add(2 * time.Hour).UnixMilli(),
	}
	watch := &model.Watch{
		ID:     "w_split",
		ShowID: show.ShowID,
		Status: model.StatusActive,
		Rules:  model.SeatRules{MinAdjacent: 2},
	}
	st.addShowAndWatch(show, watch)

	// Poll 1: seats 1-14 all open -> silent baseline
	sched.Tick(context.Background())
	sched.WaitIdle()
	if len(notifier.seatAlerts) != 0 {
		t.Fatalf("expected 0 alerts on baseline, got %d", len(notifier.seatAlerts))
	}

	// Poll 2: seat 7 sells out, splitting block 1-14 into 1-6 and 8-14 -> MUST send 0 alerts!
	sold7.Store(true)
	clk.Advance(1 * time.Minute)
	sched.Tick(context.Background())
	sched.WaitIdle()

	if len(notifier.seatAlerts) != 0 {
		t.Fatalf("expected 0 alerts when neighbor sold out splitting 1-14 -> 1-6 + 8-14, got %+v", notifier.seatAlerts)
	}
	gotShow, _ := st.GetShow(context.Background(), show.ShowID)
	dto := BuildWatchDTO(st.watches["w_split"], gotShow)
	if dto.DisplayState != model.DisplayWatching || len(dto.NotifiedSeatKeys) != 0 {
		t.Fatalf("expected WATCHING with 0 notified keys after split, got state=%s notified=%v", dto.DisplayState, dto.NotifiedSeatKeys)
	}
}

func TestSeatNewlyUnblockedH12Lifecycle(t *testing.T) {
	start := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	clk := newFakeClock(start)
	st := newMemStore()
	notifier := &fakeNotifier{}

	// Seat 11 is open in baseline; Seat 12 starts SOLD, then unblocks -> stays open -> sells out -> reopens!
	var h12Free atomic.Bool
	poller := newFakePoller(func(_ *model.TrackedShow) PollResult {
		sold := map[int]bool{12: !h12Free.Load()}
		return PollResult{
			SeatMap:    &model.NormalizedSeatMap{Rows: []model.SeatRow{makeSeatRowRange("GOLD", "H", 2, 11, 12, sold)}},
			HTTPStatus: 200,
		}
	})

	sched := NewScheduler(st, map[string]SeatPoller{model.ProviderDistrict: poller}, notifier, clk)
	sched.jitterFn = func() float64 { return 0 }

	show := &model.TrackedShow{
		ShowID:     "district:V1:S1",
		Provider:   model.ProviderDistrict,
		ShowTimeMs: start.Add(2 * time.Hour).UnixMilli(),
	}
	watch := &model.Watch{
		ID:     "w_h12",
		ShowID: show.ShowID,
		Status: model.StatusActive,
		Rules:  model.SeatRules{MinAdjacent: 2},
	}
	st.addShowAndWatch(show, watch)

	// 1. Baseline: H11 free, H12 sold -> 0 alerts
	sched.Tick(context.Background())
	sched.WaitIdle()
	if len(notifier.seatAlerts) != 0 {
		t.Fatalf("baseline alerts = %d, want 0", len(notifier.seatAlerts))
	}

	// 2. H12 newly unblocked -> 1 notification, NotifiedSeatKeys = ["GOLD|H|12"]
	h12Free.Store(true)
	clk.Advance(1 * time.Minute)
	sched.Tick(context.Background())
	sched.WaitIdle()
	if len(notifier.seatAlerts) != 1 {
		t.Fatalf("alerts after H12 unblock = %d, want 1", len(notifier.seatAlerts))
	}
	if !slices.Equal(st.watches["w_h12"].NotifiedSeatKeys, []string{"GOLD|H|12"}) {
		t.Fatalf("NotifiedSeatKeys = %v, want [GOLD|H|12]", st.watches["w_h12"].NotifiedSeatKeys)
	}
	gotShow, _ := st.GetShow(context.Background(), show.ShowID)
	dto := BuildWatchDTO(st.watches["w_h12"], gotShow)
	if dto.DisplayState != model.DisplaySeatsOpen || !slices.Equal(dto.NotifiedSeatKeys, []string{"GOLD|H|12"}) {
		t.Fatalf("unexpected DTO when H12 open: %+v", dto)
	}

	// 3. Next poll while H12 stays open -> does NOT re-notify, keeps green highlight
	clk.Advance(1 * time.Minute)
	sched.Tick(context.Background())
	sched.WaitIdle()
	if len(notifier.seatAlerts) != 1 {
		t.Fatalf("alerts while H12 still open = %d, want 1", len(notifier.seatAlerts))
	}
	if !slices.Equal(st.watches["w_h12"].NotifiedSeatKeys, []string{"GOLD|H|12"}) {
		t.Fatalf("NotifiedSeatKeys should persist while still free, got %v", st.watches["w_h12"].NotifiedSeatKeys)
	}

	// 4. H12 sells out -> clears green highlight & transitions back to WATCHING
	h12Free.Store(false)
	clk.Advance(1 * time.Minute)
	sched.Tick(context.Background())
	sched.WaitIdle()
	if len(notifier.seatAlerts) != 1 {
		t.Fatalf("alerts on H12 sellout = %d, want 1", len(notifier.seatAlerts))
	}
	if len(st.watches["w_h12"].NotifiedSeatKeys) != 0 {
		t.Fatalf("expected empty NotifiedSeatKeys after H12 sold out, got %v", st.watches["w_h12"].NotifiedSeatKeys)
	}
	gotShow, _ = st.GetShow(context.Background(), show.ShowID)
	dto = BuildWatchDTO(st.watches["w_h12"], gotShow)
	if dto.DisplayState != model.DisplayWatching {
		t.Fatalf("DisplayState after sellout = %s, want WATCHING", dto.DisplayState)
	}

	// 5. H12 reopens -> MUST re-notify!
	h12Free.Store(true)
	clk.Advance(1 * time.Minute)
	sched.Tick(context.Background())
	sched.WaitIdle()
	if len(notifier.seatAlerts) != 2 {
		t.Fatalf("alerts after H12 reopen = %d, want 2", len(notifier.seatAlerts))
	}
	if !slices.Equal(st.watches["w_h12"].NotifiedSeatKeys, []string{"GOLD|H|12"}) {
		t.Fatalf("NotifiedSeatKeys after reopen = %v, want [GOLD|H|12]", st.watches["w_h12"].NotifiedSeatKeys)
	}
}

type fakeShowtimePoller struct {
	mu    sync.Mutex
	shows []model.DiscoveredShowtimeDTO
	calls int
}

func (p *fakeShowtimePoller) PollShowtimes(_ context.Context, _ *model.ShowtimeWatch) ([]model.DiscoveredShowtimeDTO, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.calls++
	out := make([]model.DiscoveredShowtimeDTO, len(p.shows))
	copy(out, p.shows)
	return out, nil
}

func (p *fakeShowtimePoller) setShows(shows []model.DiscoveredShowtimeDTO) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.shows = shows
}

func TestShowtimeWatchBaselineNewShowAndAutoEnd(t *testing.T) {
	// 2026-11-28 12:00 UTC = 17:30 IST -> todayIST = 2026-11-28, tomorrowIST = 2026-11-29
	start := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	clk := newFakeClock(start)
	st := newMemStore()
	notifier := &fakeNotifier{}
	swPoller := &fakeShowtimePoller{}
	swPoller.setShows([]model.DiscoveredShowtimeDTO{
		{VenueCode: "1041684", VenueName: "AMB Cinemas", SessionID: "S1", ShowDate: "2026-11-28", ShowTimeIST: "04:00 PM", Format: "2D"},
		{VenueCode: "9999999", VenueName: "Other Mall", SessionID: "S_OTHER", ShowDate: "2026-11-28", ShowTimeIST: "05:00 PM", Format: "2D"},
	})

	sched := NewScheduler(st, nil, notifier, clk)
	sched.SetShowtimePoller(swPoller)

	swSpecific := &model.ShowtimeWatch{
		ID:         "sw_1",
		Provider:   model.ProviderDistrict,
		MovieTitle: "Bhogi",
		MovieID:    "Sv5grplFiK",
		VenueCode:  "1041684",
		VenueName:  "AMB Cinemas",
		ShowDate:   "2026-11-28",
		Status:     model.StatusActive,
	}
	swWildcard := &model.ShowtimeWatch{
		ID:               "sw_wild",
		Provider:         model.ProviderDistrict,
		MovieTitle:       "Bhogi",
		MovieID:          "Sv5grplFiK",
		VenueCode:        "*",
		VenueName:        "Any theater",
		ShowDate:         "2026-11-28",
		KnownSessionIDs:  []string{"S1", "S_OTHER"},
		BaselineCaptured: true,
		Status:           model.StatusActive,
	}
	swPast := &model.ShowtimeWatch{
		ID:         "sw_past",
		Provider:   model.ProviderDistrict,
		MovieTitle: "Old",
		MovieID:    "OLD1",
		VenueCode:  "1041684",
		ShowDate:   "2026-11-27",
		Status:     model.StatusActive,
	}
	st.addShowtimeWatch(swSpecific)
	st.addShowtimeWatch(swWildcard)
	st.addShowtimeWatch(swPast)

	ctx := context.Background()

	// Tick 1: sw_past auto-ends without polling; sw_1 captures baseline [S1] silently (0 alerts); sw_wild sees nothing new (0 alerts)
	sched.Tick(ctx)
	sched.WaitIdle()

	if st.showtimeWatches["sw_past"].Status != model.StatusEnded {
		t.Fatalf("expected sw_past to be ENDED, got %s", st.showtimeWatches["sw_past"].Status)
	}
	if len(notifier.newShowAlerts) != 0 {
		t.Fatalf("expected 0 newShowAlerts on baseline, got %+v", notifier.newShowAlerts)
	}
	if !st.showtimeWatches["sw_1"].BaselineCaptured || !slices.Equal(st.showtimeWatches["sw_1"].KnownSessionIDs, []string{"S1"}) {
		t.Fatalf("expected sw_1 baseline [S1], got %+v", st.showtimeWatches["sw_1"])
	}

	// Add a new show S2 at venue 1041684 -> fires 1 alert for sw_1 and 1 for sw_wild
	swPoller.setShows([]model.DiscoveredShowtimeDTO{
		{VenueCode: "1041684", VenueName: "AMB Cinemas", SessionID: "S1", ShowDate: "2026-11-28", ShowTimeIST: "04:00 PM", Format: "2D"},
		{VenueCode: "1041684", VenueName: "AMB Cinemas", SessionID: "S2", ShowDate: "2026-11-28", ShowTimeIST: "07:30 PM", Format: "IMAX"},
		{VenueCode: "9999999", VenueName: "Other Mall", SessionID: "S_OTHER", ShowDate: "2026-11-28", ShowTimeIST: "05:00 PM", Format: "2D"},
	})
	clk.Advance(2 * time.Minute)
	sched.Tick(ctx)
	sched.WaitIdle()

	if len(notifier.newShowAlerts) != 2 {
		t.Fatalf("expected 2 newShowAlerts (specific + wildcard), got %+v", notifier.newShowAlerts)
	}
	var gotSpecificLabel, gotWildLabel string
	for _, a := range notifier.newShowAlerts {
		if a.watchID == "sw_1" {
			gotSpecificLabel = a.addedLabels[0]
		}
		if a.watchID == "sw_wild" {
			gotWildLabel = a.addedLabels[0]
		}
	}
	if gotSpecificLabel != "07:30 PM · IMAX" {
		t.Fatalf("specific label = %q, want '07:30 PM · IMAX'", gotSpecificLabel)
	}
	if gotWildLabel != "AMB Cinemas: 07:30 PM · IMAX" {
		t.Fatalf("wildcard label = %q, want 'AMB Cinemas: 07:30 PM · IMAX'", gotWildLabel)
	}

	// Next poll with same showtimes -> MUST NOT re-alert!
	clk.Advance(2 * time.Minute)
	sched.Tick(ctx)
	sched.WaitIdle()
	if len(notifier.newShowAlerts) != 2 {
		t.Fatalf("expected no duplicate newShowAlerts on next poll, got %d", len(notifier.newShowAlerts))
	}
	if !slices.Equal(st.showtimeWatches["sw_1"].NewShows, []string{"07:30 PM · IMAX"}) {
		t.Fatalf("unexpected sw_1 NewShows: %v", st.showtimeWatches["sw_1"].NewShows)
	}
}
