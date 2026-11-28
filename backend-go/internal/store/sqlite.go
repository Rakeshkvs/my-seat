package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"

	"myseat/internal/model"
)

var ErrNotFound = sql.ErrNoRows

type Store struct {
	db *sql.DB
}

func Open(dbPath string) (*Store, error) {
	if dbPath != ":memory:" && !strings.HasPrefix(dbPath, "file:") {
		dir := filepath.Dir(dbPath)
		if dir != "" && dir != "." {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return nil, fmt.Errorf("create db dir: %w", err)
			}
		}
	}

	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}

	// Single connection prevents SQLITE_BUSY under concurrent goroutines on single-file WAL.
	db.SetMaxOpenConns(1)

	pragmas := []string{
		"PRAGMA journal_mode=WAL;",
		"PRAGMA busy_timeout=5000;",
		"PRAGMA foreign_keys=ON;",
	}
	for _, p := range pragmas {
		if _, err := db.Exec(p); err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("exec %s: %w", p, err)
		}
	}

	if err := migrate(db); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("migrate: %w", err)
	}

	return &Store{db: db}, nil
}

func migrate(db *sql.DB) error {
	const schema = `
CREATE TABLE IF NOT EXISTS tracked_shows (
	show_id TEXT PRIMARY KEY,
	provider TEXT NOT NULL,
	movie_title TEXT NOT NULL,
	movie_id TEXT NOT NULL DEFAULT '',
	content_id TEXT NOT NULL DEFAULT '',
	city TEXT NOT NULL DEFAULT '',
	city_slug TEXT NOT NULL DEFAULT '',
	city_id INTEGER NOT NULL DEFAULT 0,
	region_code TEXT NOT NULL DEFAULT '',
	venue_name TEXT NOT NULL DEFAULT '',
	venue_code TEXT NOT NULL DEFAULT '',
	session_id TEXT NOT NULL DEFAULT '',
	provider_id TEXT NOT NULL DEFAULT '',
	movie_code TEXT NOT NULL DEFAULT '',
	format_code TEXT NOT NULL DEFAULT '',
	enc_session_id TEXT NOT NULL DEFAULT '',
	show_time_ms INTEGER NOT NULL DEFAULT 0,
	show_date TEXT NOT NULL DEFAULT '',
	date_code TEXT NOT NULL DEFAULT '',
	format TEXT NOT NULL DEFAULT '',
	language TEXT NOT NULL DEFAULT '',
	area_prices_json TEXT NOT NULL DEFAULT '{}',
	consecutive_failures INTEGER NOT NULL DEFAULT 0,
	failure_alert_sent INTEGER NOT NULL DEFAULT 0,
	last_checked_ms INTEGER NOT NULL DEFAULT 0,
	last_http_status INTEGER NOT NULL DEFAULT 0,
	last_error TEXT NOT NULL DEFAULT '',
	next_poll_ms INTEGER NOT NULL DEFAULT 0,
	cached_seat_map_json TEXT NOT NULL DEFAULT ''
);

	CREATE TABLE IF NOT EXISTS watches (
	id TEXT PRIMARY KEY,
	show_id TEXT NOT NULL REFERENCES tracked_shows(show_id) ON DELETE CASCADE,
	movie_group_key TEXT NOT NULL,
	min_adjacent INTEGER NOT NULL DEFAULT 1,
	skip_front_rows INTEGER NOT NULL DEFAULT 0,
	bestseller_only INTEGER NOT NULL DEFAULT 0,
	status TEXT NOT NULL DEFAULT 'ACTIVE',
	priority INTEGER NOT NULL DEFAULT 0,
	last_alerted_keys_json TEXT NOT NULL DEFAULT '[]',
	baseline_captured INTEGER NOT NULL DEFAULT 0,
	known_free_keys_json TEXT NOT NULL DEFAULT '[]',
	notified_seat_keys_json TEXT NOT NULL DEFAULT '[]',
	created_at_ms INTEGER NOT NULL DEFAULT 0,
	updated_at_ms INTEGER NOT NULL DEFAULT 0
);

CREATE INDEX IF NOT EXISTS idx_watches_show_id ON watches(show_id);
CREATE INDEX IF NOT EXISTS idx_watches_status ON watches(status);
CREATE INDEX IF NOT EXISTS idx_watches_group ON watches(movie_group_key);

CREATE TABLE IF NOT EXISTS showtime_watches (
	id TEXT PRIMARY KEY,
	provider TEXT NOT NULL,
	movie_group_key TEXT NOT NULL,
	movie_title TEXT NOT NULL,
	movie_id TEXT NOT NULL,
	content_id TEXT NOT NULL DEFAULT '',
	city TEXT NOT NULL DEFAULT '',
	city_slug TEXT NOT NULL DEFAULT '',
	city_id INTEGER NOT NULL DEFAULT 0,
	venue_code TEXT NOT NULL,
	venue_name TEXT NOT NULL DEFAULT '',
	show_date TEXT NOT NULL,
	known_session_ids_json TEXT NOT NULL DEFAULT '[]',
	baseline_captured INTEGER NOT NULL DEFAULT 0,
	new_shows_json TEXT NOT NULL DEFAULT '[]',
	status TEXT NOT NULL DEFAULT 'ACTIVE',
	last_checked_ms INTEGER NOT NULL DEFAULT 0,
	last_error TEXT NOT NULL DEFAULT '',
	next_poll_ms INTEGER NOT NULL DEFAULT 0,
	created_at_ms INTEGER NOT NULL DEFAULT 0,
	updated_at_ms INTEGER NOT NULL DEFAULT 0
);

CREATE INDEX IF NOT EXISTS idx_showtime_watches_status ON showtime_watches(status);
CREATE INDEX IF NOT EXISTS idx_showtime_watches_group ON showtime_watches(movie_group_key);
CREATE INDEX IF NOT EXISTS idx_showtime_watches_lookup ON showtime_watches(provider, movie_id, venue_code, show_date);

CREATE TABLE IF NOT EXISTS device_tokens (
	id INTEGER PRIMARY KEY CHECK (id = 1),
	token TEXT NOT NULL DEFAULT '',
	updated_at_ms INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS provider_cookies (
	provider TEXT PRIMARY KEY,
	cookie TEXT NOT NULL DEFAULT '',
	updated_at_ms INTEGER NOT NULL DEFAULT 0
);
`
	if _, err := db.Exec(schema); err != nil {
		return err
	}

	return ensureWatchesColumns(db)
}

func ensureWatchesColumns(db *sql.DB) error {
	rows, err := db.Query(`PRAGMA table_info(watches);`)
	if err != nil {
		return fmt.Errorf("pragma table_info(watches): %w", err)
	}
	defer rows.Close()

	existing := make(map[string]bool)
	for rows.Next() {
		var cid int
		var name, colType string
		var notNull int
		var dflt sql.NullString
		var pk int
		if err := rows.Scan(&cid, &name, &colType, &notNull, &dflt, &pk); err != nil {
			return fmt.Errorf("scan table_info(watches): %w", err)
		}
		existing[name] = true
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("iterate table_info(watches): %w", err)
	}

	migrations := []struct {
		col string
		ddl string
	}{
		{"baseline_captured", `ALTER TABLE watches ADD COLUMN baseline_captured INTEGER NOT NULL DEFAULT 0;`},
		{"known_free_keys_json", `ALTER TABLE watches ADD COLUMN known_free_keys_json TEXT NOT NULL DEFAULT '[]';`},
		{"notified_seat_keys_json", `ALTER TABLE watches ADD COLUMN notified_seat_keys_json TEXT NOT NULL DEFAULT '[]';`},
	}
	for _, m := range migrations {
		if !existing[m.col] {
			if _, err := db.Exec(m.ddl); err != nil {
				return fmt.Errorf("add column %s: %w", m.col, err)
			}
		}
	}
	return nil
}

func (s *Store) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

func (s *Store) UpsertDeviceToken(ctx context.Context, token string) error {
	now := time.Now().UnixMilli()
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO device_tokens (id, token, updated_at_ms)
		VALUES (1, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			token = excluded.token,
			updated_at_ms = excluded.updated_at_ms
	`, strings.TrimSpace(token), now)
	return err
}

func (s *Store) GetLatestDeviceToken(ctx context.Context) (string, error) {
	var token string
	err := s.db.QueryRowContext(ctx, `SELECT token FROM device_tokens WHERE id = 1`).Scan(&token)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return token, err
}

func (s *Store) SetProviderCookie(ctx context.Context, provider, cookie string) error {
	now := time.Now().UnixMilli()
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO provider_cookies (provider, cookie, updated_at_ms)
		VALUES (?, ?, ?)
		ON CONFLICT(provider) DO UPDATE SET
			cookie = excluded.cookie,
			updated_at_ms = excluded.updated_at_ms
	`, strings.ToLower(strings.TrimSpace(provider)), cookie, now)
	return err
}

func (s *Store) GetProviderCookie(ctx context.Context, provider string) (string, error) {
	var cookie string
	err := s.db.QueryRowContext(ctx, `SELECT cookie FROM provider_cookies WHERE provider = ?`,
		strings.ToLower(strings.TrimSpace(provider)),
	).Scan(&cookie)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return cookie, err
}

func (s *Store) CreateWatchesBulk(
	ctx context.Context,
	shows []model.DiscoveredShowtimeDTO,
	rules model.SeatRules,
	priority bool,
) ([]*model.Watch, []*model.TrackedShow, error) {
	rules = rules.Normalize()
	now := time.Now().UnixMilli()

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = tx.Rollback() }()

	outWatches := make([]*model.Watch, 0, len(shows))
	outShows := make([]*model.TrackedShow, 0, len(shows))
	seenWatchIDs := make(map[string]int, len(shows))

	for _, dto := range shows {
		showID := model.MakeShowID(dto.Provider, dto.VenueCode, dto.SessionID)
		areaPricesJSON, err := marshalAreaPrices(dto.AreaPrices)
		if err != nil {
			return nil, nil, fmt.Errorf("marshal area prices: %w", err)
		}

		_, err = tx.ExecContext(ctx, `
			INSERT INTO tracked_shows (
				show_id, provider, movie_title, movie_id, content_id,
				city, city_slug, city_id, region_code, venue_name, venue_code, session_id,
				provider_id, movie_code, format_code, enc_session_id,
				show_time_ms, show_date, date_code, format, language, area_prices_json
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(show_id) DO UPDATE SET
				movie_title = CASE WHEN excluded.movie_title != '' THEN excluded.movie_title ELSE tracked_shows.movie_title END,
				movie_id = CASE WHEN excluded.movie_id != '' THEN excluded.movie_id ELSE tracked_shows.movie_id END,
				content_id = CASE WHEN excluded.content_id != '' THEN excluded.content_id ELSE tracked_shows.content_id END,
				city = CASE WHEN excluded.city != '' THEN excluded.city ELSE tracked_shows.city END,
				city_slug = CASE WHEN excluded.city_slug != '' THEN excluded.city_slug ELSE tracked_shows.city_slug END,
				city_id = CASE WHEN excluded.city_id != 0 THEN excluded.city_id ELSE tracked_shows.city_id END,
				region_code = CASE WHEN excluded.region_code != '' THEN excluded.region_code ELSE tracked_shows.region_code END,
				venue_name = CASE WHEN excluded.venue_name != '' THEN excluded.venue_name ELSE tracked_shows.venue_name END,
				provider_id = CASE WHEN excluded.provider_id != '' THEN excluded.provider_id ELSE tracked_shows.provider_id END,
				movie_code = CASE WHEN excluded.movie_code != '' THEN excluded.movie_code ELSE tracked_shows.movie_code END,
				format_code = CASE WHEN excluded.format_code != '' THEN excluded.format_code ELSE tracked_shows.format_code END,
				enc_session_id = CASE WHEN excluded.enc_session_id != '' THEN excluded.enc_session_id ELSE tracked_shows.enc_session_id END,
				show_time_ms = CASE WHEN excluded.show_time_ms != 0 THEN excluded.show_time_ms ELSE tracked_shows.show_time_ms END,
				show_date = CASE WHEN excluded.show_date != '' THEN excluded.show_date ELSE tracked_shows.show_date END,
				date_code = CASE WHEN excluded.date_code != '' THEN excluded.date_code ELSE tracked_shows.date_code END,
				format = CASE WHEN excluded.format != '' THEN excluded.format ELSE tracked_shows.format END,
				language = CASE WHEN excluded.language != '' THEN excluded.language ELSE tracked_shows.language END,
				area_prices_json = CASE WHEN excluded.area_prices_json != '{}' THEN excluded.area_prices_json ELSE tracked_shows.area_prices_json END
		`,
			showID, dto.Provider, dto.MovieTitle, dto.MovieID, dto.ContentID,
			dto.City, dto.CitySlug, dto.CityID, dto.RegionCode, dto.VenueName, dto.VenueCode, dto.SessionID,
			dto.ProviderID, dto.MovieCode, dto.FormatCode, dto.EncSessionID,
			dto.ShowTimeMs, dto.ShowDate, dto.DateCode, dto.Format, dto.Language, areaPricesJSON,
		)
		if err != nil {
			return nil, nil, fmt.Errorf("upsert tracked_show %s: %w", showID, err)
		}

		groupKey := model.MakeMovieGroupKey(dto.MovieTitle, dto.City)

		var existingID, oldStatus string
		var oldMinAdj, oldSkipFront int
		var oldBestOnly, oldBaseline int
		var oldKeysJSON, oldKnownJSON, oldNotifiedJSON string
		err = tx.QueryRowContext(ctx, `
			SELECT id, status, min_adjacent, skip_front_rows, bestseller_only,
				last_alerted_keys_json, baseline_captured, known_free_keys_json, notified_seat_keys_json
			FROM watches
			WHERE show_id = ?
			ORDER BY created_at_ms DESC
			LIMIT 1
		`, showID).Scan(
			&existingID, &oldStatus, &oldMinAdj, &oldSkipFront, &oldBestOnly,
			&oldKeysJSON, &oldBaseline, &oldKnownJSON, &oldNotifiedJSON,
		)

		var watchID string
		if err == nil {
			watchID = existingID
			keysJSON := oldKeysJSON
			baseline := oldBaseline
			knownJSON := oldKnownJSON
			notifiedJSON := oldNotifiedJSON
			if oldStatus != model.StatusActive {
				// Reactivating a paused/ended watch captures a fresh silent baseline on next poll.
				baseline = 0
				knownJSON = "[]"
				notifiedJSON = "[]"
				keysJSON = "[]"
			} else if oldMinAdj != rules.MinAdjacent || oldSkipFront != rules.SkipFrontRows || (oldBestOnly != 0) != rules.BestsellerOnly {
				keysJSON = "[]"
			}
			_, err = tx.ExecContext(ctx, `
				UPDATE watches
				SET movie_group_key = ?,
					min_adjacent = ?,
					skip_front_rows = ?,
					bestseller_only = ?,
					status = ?,
					priority = ?,
					last_alerted_keys_json = ?,
					baseline_captured = ?,
					known_free_keys_json = ?,
					notified_seat_keys_json = ?,
					updated_at_ms = ?
				WHERE id = ?
			`, groupKey, rules.MinAdjacent, rules.SkipFrontRows, boolToInt(rules.BestsellerOnly),
				model.StatusActive, boolToInt(priority), keysJSON, baseline, knownJSON, notifiedJSON, now, watchID)
			if err != nil {
				return nil, nil, fmt.Errorf("update existing watch %s: %w", watchID, err)
			}
		} else if errors.Is(err, sql.ErrNoRows) {
			watchID, err = newWatchID()
			if err != nil {
				return nil, nil, err
			}
			_, err = tx.ExecContext(ctx, `
				INSERT INTO watches (
					id, show_id, movie_group_key, min_adjacent, skip_front_rows,
					bestseller_only, status, priority, last_alerted_keys_json,
					baseline_captured, known_free_keys_json, notified_seat_keys_json,
					created_at_ms, updated_at_ms
				) VALUES (?, ?, ?, ?, ?, ?, ?, ?, '[]', 0, '[]', '[]', ?, ?)
			`, watchID, showID, groupKey, rules.MinAdjacent, rules.SkipFrontRows,
				boolToInt(rules.BestsellerOnly), model.StatusActive, boolToInt(priority), now, now)
			if err != nil {
				return nil, nil, fmt.Errorf("insert watch %s: %w", watchID, err)
			}
		} else {
			return nil, nil, fmt.Errorf("check existing watch for %s: %w", showID, err)
		}

		watch, err := getWatchTx(ctx, tx, watchID)
		if err != nil {
			return nil, nil, err
		}
		show, err := getShowTx(ctx, tx, showID)
		if err != nil {
			return nil, nil, err
		}

		if idx, exists := seenWatchIDs[watch.ID]; exists {
			outWatches[idx] = watch
			outShows[idx] = show
		} else {
			seenWatchIDs[watch.ID] = len(outWatches)
			outWatches = append(outWatches, watch)
			outShows = append(outShows, show)
		}
	}

	if err := tx.Commit(); err != nil {
		return nil, nil, err
	}
	return outWatches, outShows, nil
}

func (s *Store) ListAllWatchesAndShows(ctx context.Context) ([]*model.Watch, map[string]*model.TrackedShow, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT `+watchColumns+`
		FROM watches
		ORDER BY created_at_ms ASC, id ASC
	`)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()

	var watches []*model.Watch
	for rows.Next() {
		w, err := scanWatch(rows)
		if err != nil {
			return nil, nil, err
		}
		watches = append(watches, w)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}

	showRows, err := s.db.QueryContext(ctx, `SELECT `+showColumns+` FROM tracked_shows`)
	if err != nil {
		return nil, nil, err
	}
	defer showRows.Close()

	shows := make(map[string]*model.TrackedShow)
	for showRows.Next() {
		sh, err := scanShow(showRows)
		if err != nil {
			return nil, nil, err
		}
		shows[sh.ShowID] = sh
	}
	if err := showRows.Err(); err != nil {
		return nil, nil, err
	}

	return watches, shows, nil
}

func (s *Store) ListActiveShowsAndWatches(ctx context.Context) ([]*model.TrackedShow, map[string][]*model.Watch, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT `+watchColumns+`
		FROM watches
		WHERE status = ?
		ORDER BY created_at_ms ASC, id ASC
	`, model.StatusActive)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()

	watchesByShow := make(map[string][]*model.Watch)
	for rows.Next() {
		w, err := scanWatch(rows)
		if err != nil {
			return nil, nil, err
		}
		watchesByShow[w.ShowID] = append(watchesByShow[w.ShowID], w)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}

	if len(watchesByShow) == 0 {
		return nil, watchesByShow, nil
	}

	showRows, err := s.db.QueryContext(ctx, `
		SELECT DISTINCT `+prefixedShowColumnsNoSeatMap("ts")+`
		FROM tracked_shows ts
		INNER JOIN watches w ON w.show_id = ts.show_id
		WHERE w.status = ?
		ORDER BY ts.next_poll_ms ASC, ts.show_time_ms ASC
	`, model.StatusActive)
	if err != nil {
		return nil, nil, err
	}
	defer showRows.Close()

	var shows []*model.TrackedShow
	for showRows.Next() {
		sh, err := scanShow(showRows)
		if err != nil {
			return nil, nil, err
		}
		shows = append(shows, sh)
	}
	if err := showRows.Err(); err != nil {
		return nil, nil, err
	}

	return shows, watchesByShow, nil
}

func (s *Store) GetWatch(ctx context.Context, watchID string) (*model.Watch, *model.TrackedShow, error) {
	w, err := getWatchTx(ctx, s.db, watchID)
	if err != nil {
		return nil, nil, err
	}
	sh, err := getShowTx(ctx, s.db, w.ShowID)
	if err != nil {
		return nil, nil, err
	}
	return w, sh, nil
}

func (s *Store) GetShow(ctx context.Context, showID string) (*model.TrackedShow, error) {
	return getShowTx(ctx, s.db, showID)
}

func (s *Store) GetWatchesForShow(ctx context.Context, showID string) ([]*model.Watch, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT `+watchColumns+`
		FROM watches
		WHERE show_id = ?
		ORDER BY created_at_ms ASC, id ASC
	`, showID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []*model.Watch
	for rows.Next() {
		w, err := scanWatch(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

func (s *Store) UpdateWatch(ctx context.Context, watchID string, req model.UpdateWatchRequest) (*model.Watch, *model.TrackedShow, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = tx.Rollback() }()

	w, err := getWatchTx(ctx, tx, watchID)
	if err != nil {
		return nil, nil, err
	}

	if req.Rules != nil {
		// Keep BaselineCaptured, KnownFreeSeatKeys, and NotifiedSeatKeys intact so rule edits never re-buzz for already-open seats.
		w.Rules = req.Rules.Normalize()
	}
	if req.Status != nil {
		st := strings.ToUpper(strings.TrimSpace(*req.Status))
		switch st {
		case model.StatusActive, model.StatusPaused, model.StatusEnded:
			w.Status = st
		default:
			return nil, nil, fmt.Errorf("invalid watch status %q", *req.Status)
		}
	}
	if req.Priority != nil {
		w.Priority = *req.Priority
	}
	w.UpdatedAtMs = time.Now().UnixMilli()

	keysJSON, err := marshalStringSlice(w.LastAlertedBlockKeys)
	if err != nil {
		return nil, nil, err
	}

	_, err = tx.ExecContext(ctx, `
		UPDATE watches
		SET min_adjacent = ?,
			skip_front_rows = ?,
			bestseller_only = ?,
			status = ?,
			priority = ?,
			last_alerted_keys_json = ?,
			updated_at_ms = ?
		WHERE id = ?
	`, w.Rules.MinAdjacent, w.Rules.SkipFrontRows, boolToInt(w.Rules.BestsellerOnly),
		w.Status, boolToInt(w.Priority), keysJSON, w.UpdatedAtMs, w.ID)
	if err != nil {
		return nil, nil, err
	}

	sh, err := getShowTx(ctx, tx, w.ShowID)
	if err != nil {
		return nil, nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, nil, err
	}
	return w, sh, nil
}

func (s *Store) DeleteWatch(ctx context.Context, watchID string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var showID string
	err = tx.QueryRowContext(ctx, `SELECT show_id FROM watches WHERE id = ?`, watchID).Scan(&showID)
	if err != nil {
		return err
	}

	if _, err := tx.ExecContext(ctx, `DELETE FROM watches WHERE id = ?`, watchID); err != nil {
		return err
	}

	var remaining int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM watches WHERE show_id = ?`, showID).Scan(&remaining); err != nil {
		return err
	}
	if remaining == 0 {
		if _, err := tx.ExecContext(ctx, `DELETE FROM tracked_shows WHERE show_id = ?`, showID); err != nil {
			return err
		}
	}

	return tx.Commit()
}

func (s *Store) StopAllByMovieGroup(ctx context.Context, groupKey string) (int, error) {
	norm := strings.ToLower(strings.TrimSpace(groupKey))

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()

	rows, err := tx.QueryContext(ctx, `SELECT DISTINCT show_id FROM watches WHERE LOWER(movie_group_key) = ?`, norm)
	if err != nil {
		return 0, err
	}
	var affectedShows []string
	for rows.Next() {
		var showID string
		if err := rows.Scan(&showID); err != nil {
			_ = rows.Close()
			return 0, err
		}
		affectedShows = append(affectedShows, showID)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return 0, err
	}
	_ = rows.Close()

	res, err := tx.ExecContext(ctx, `DELETE FROM watches WHERE LOWER(movie_group_key) = ?`, norm)
	if err != nil {
		return 0, err
	}
	watchDeleted, err := res.RowsAffected()
	if err != nil {
		return 0, err
	}

	for _, showID := range affectedShows {
		var remaining int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM watches WHERE show_id = ?`, showID).Scan(&remaining); err != nil {
			return 0, err
		}
		if remaining == 0 {
			if _, err := tx.ExecContext(ctx, `DELETE FROM tracked_shows WHERE show_id = ?`, showID); err != nil {
				return 0, err
			}
		}
	}

	swRes, err := tx.ExecContext(ctx, `DELETE FROM showtime_watches WHERE LOWER(movie_group_key) = ?`, norm)
	if err != nil {
		return 0, err
	}
	swDeleted, err := swRes.RowsAffected()
	if err != nil {
		return 0, err
	}

	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return int(watchDeleted + swDeleted), nil
}

func (s *Store) UpdateShowPollState(ctx context.Context, show *model.TrackedShow) error {
	var seatMapJSON string
	if show.CachedSeatMap != nil {
		b, err := json.Marshal(show.CachedSeatMap)
		if err != nil {
			return fmt.Errorf("marshal cached seat map: %w", err)
		}
		seatMapJSON = string(b)
	}

	res, err := s.db.ExecContext(ctx, `
		UPDATE tracked_shows
		SET consecutive_failures = ?,
			failure_alert_sent = ?,
			last_checked_ms = ?,
			last_http_status = ?,
			last_error = ?,
			next_poll_ms = ?,
			cached_seat_map_json = CASE WHEN ? != '' THEN ? ELSE cached_seat_map_json END
		WHERE show_id = ?
	`, show.ConsecutiveFailures, boolToInt(show.FailureAlertSent),
		show.LastCheckedMs, show.LastHttpStatus, show.LastError,
		show.NextPollMs, seatMapJSON, seatMapJSON, show.ShowID)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) UpdateWatchAlertState(ctx context.Context, watchID string, lastAlertedKeys []string) error {
	keysJSON, err := marshalStringSlice(lastAlertedKeys)
	if err != nil {
		return err
	}
	now := time.Now().UnixMilli()
	res, err := s.db.ExecContext(ctx, `
		UPDATE watches
		SET last_alerted_keys_json = ?, updated_at_ms = ?
		WHERE id = ?
	`, keysJSON, now, watchID)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) UpdateWatchTrackingState(
	ctx context.Context,
	watchID string,
	baselineCaptured bool,
	knownFreeKeys, notifiedSeatKeys, lastAlertedBlockKeys []string,
) error {
	knownJSON, err := marshalStringSlice(knownFreeKeys)
	if err != nil {
		return err
	}
	notifiedJSON, err := marshalStringSlice(notifiedSeatKeys)
	if err != nil {
		return err
	}
	alertedJSON, err := marshalStringSlice(lastAlertedBlockKeys)
	if err != nil {
		return err
	}
	now := time.Now().UnixMilli()
	res, err := s.db.ExecContext(ctx, `
		UPDATE watches
		SET baseline_captured = ?,
			known_free_keys_json = ?,
			notified_seat_keys_json = ?,
			last_alerted_keys_json = ?,
			updated_at_ms = ?
		WHERE id = ?
	`, boolToInt(baselineCaptured), knownJSON, notifiedJSON, alertedJSON, now, watchID)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) CreateShowtimeWatch(ctx context.Context, req model.CreateShowtimeWatchRequest) (*model.ShowtimeWatch, error) {
	now := time.Now().UnixMilli()
	provider := strings.ToLower(strings.TrimSpace(req.Provider))
	movieTitle := strings.TrimSpace(req.MovieTitle)
	movieID := strings.TrimSpace(req.MovieID)
	contentID := strings.TrimSpace(req.ContentID)
	city := strings.TrimSpace(req.City)
	citySlug := strings.TrimSpace(req.CitySlug)
	venueCode := strings.TrimSpace(req.VenueCode)
	venueName := strings.TrimSpace(req.VenueName)
	showDate := strings.TrimSpace(req.ShowDate)
	groupKey := model.MakeMovieGroupKey(movieTitle, city)

	knownIDs := cleanNonNilStrings(req.KnownSessionIDs)
	baselineCaptured := len(knownIDs) > 0
	knownJSON, err := marshalStringSlice(knownIDs)
	if err != nil {
		return nil, err
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	var existingID string
	err = tx.QueryRowContext(ctx, `
		SELECT id FROM showtime_watches
		WHERE provider = ? AND movie_id = ? AND venue_code = ? AND show_date = ?
		ORDER BY created_at_ms DESC
		LIMIT 1
	`, provider, movieID, venueCode, showDate).Scan(&existingID)

	var swID string
	if err == nil {
		swID = existingID
		_, err = tx.ExecContext(ctx, `
			UPDATE showtime_watches
			SET movie_group_key = ?,
				movie_title = ?,
				content_id = CASE WHEN ? != '' THEN ? ELSE content_id END,
				city = CASE WHEN ? != '' THEN ? ELSE city END,
				city_slug = CASE WHEN ? != '' THEN ? ELSE city_slug END,
				city_id = CASE WHEN ? != 0 THEN ? ELSE city_id END,
				venue_name = CASE WHEN ? != '' THEN ? ELSE venue_name END,
				known_session_ids_json = ?,
				baseline_captured = ?,
				new_shows_json = '[]',
				status = ?,
				last_error = '',
				next_poll_ms = 0,
				updated_at_ms = ?
			WHERE id = ?
		`, groupKey, movieTitle,
			contentID, contentID,
			city, city,
			citySlug, citySlug,
			req.CityID, req.CityID,
			venueName, venueName,
			knownJSON, boolToInt(baselineCaptured), model.StatusActive, now, swID)
		if err != nil {
			return nil, fmt.Errorf("update existing showtime watch %s: %w", swID, err)
		}
	} else if errors.Is(err, sql.ErrNoRows) {
		swID, err = newShowtimeWatchID()
		if err != nil {
			return nil, err
		}
		_, err = tx.ExecContext(ctx, `
			INSERT INTO showtime_watches (
				id, provider, movie_group_key, movie_title, movie_id, content_id,
				city, city_slug, city_id, venue_code, venue_name, show_date,
				known_session_ids_json, baseline_captured, new_shows_json,
				status, last_checked_ms, last_error, next_poll_ms, created_at_ms, updated_at_ms
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, '[]', ?, 0, '', 0, ?, ?)
		`, swID, provider, groupKey, movieTitle, movieID, contentID,
			city, citySlug, req.CityID, venueCode, venueName, showDate,
			knownJSON, boolToInt(baselineCaptured), model.StatusActive, now, now)
		if err != nil {
			return nil, fmt.Errorf("insert showtime watch %s: %w", swID, err)
		}
	} else {
		return nil, fmt.Errorf("check existing showtime watch: %w", err)
	}

	sw, err := getShowtimeWatchTx(ctx, tx, swID)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return sw, nil
}

func (s *Store) ListShowtimeWatches(ctx context.Context) ([]*model.ShowtimeWatch, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT `+showtimeWatchColumns+`
		FROM showtime_watches
		ORDER BY created_at_ms ASC, id ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []*model.ShowtimeWatch
	for rows.Next() {
		sw, err := scanShowtimeWatch(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, sw)
	}
	return out, rows.Err()
}

func (s *Store) ListActiveShowtimeWatches(ctx context.Context) ([]*model.ShowtimeWatch, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT `+showtimeWatchColumns+`
		FROM showtime_watches
		WHERE status = ?
		ORDER BY next_poll_ms ASC, created_at_ms ASC, id ASC
	`, model.StatusActive)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []*model.ShowtimeWatch
	for rows.Next() {
		sw, err := scanShowtimeWatch(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, sw)
	}
	return out, rows.Err()
}

func (s *Store) GetShowtimeWatch(ctx context.Context, id string) (*model.ShowtimeWatch, error) {
	return getShowtimeWatchTx(ctx, s.db, id)
}

func (s *Store) UpdateShowtimeWatchState(ctx context.Context, sw *model.ShowtimeWatch) error {
	if sw == nil {
		return errors.New("nil showtime watch")
	}
	knownJSON, err := marshalStringSlice(sw.KnownSessionIDs)
	if err != nil {
		return err
	}
	newShowsJSON, err := marshalStringSlice(sw.NewShows)
	if err != nil {
		return err
	}
	now := time.Now().UnixMilli()
	if sw.UpdatedAtMs > 0 {
		now = sw.UpdatedAtMs
	}
	res, err := s.db.ExecContext(ctx, `
		UPDATE showtime_watches
		SET known_session_ids_json = ?,
			baseline_captured = ?,
			new_shows_json = ?,
			status = ?,
			last_checked_ms = ?,
			last_error = ?,
			next_poll_ms = ?,
			updated_at_ms = ?
		WHERE id = ?
	`, knownJSON, boolToInt(sw.BaselineCaptured), newShowsJSON, sw.Status,
		sw.LastCheckedMs, sw.LastError, sw.NextPollMs, now, sw.ID)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) DeleteShowtimeWatch(ctx context.Context, id string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM showtime_watches WHERE id = ?`, id)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) EndShowWatches(ctx context.Context, showID string) error {
	now := time.Now().UnixMilli()
	_, err := s.db.ExecContext(ctx, `
		UPDATE watches
		SET status = ?, updated_at_ms = ?
		WHERE show_id = ? AND status != ?
	`, model.StatusEnded, now, showID, model.StatusEnded)
	return err
}

const watchColumns = `id, show_id, movie_group_key, min_adjacent, skip_front_rows, bestseller_only, status, priority, last_alerted_keys_json, baseline_captured, known_free_keys_json, notified_seat_keys_json, created_at_ms, updated_at_ms`

const showtimeWatchColumns = `id, provider, movie_group_key, movie_title, movie_id, content_id, city, city_slug, city_id, venue_code, venue_name, show_date, known_session_ids_json, baseline_captured, new_shows_json, status, last_checked_ms, last_error, next_poll_ms, created_at_ms, updated_at_ms`

const showColumns = `show_id, provider, movie_title, movie_id, content_id, city, city_slug, city_id, region_code, venue_name, venue_code, session_id, provider_id, movie_code, format_code, enc_session_id, show_time_ms, show_date, date_code, format, language, area_prices_json, consecutive_failures, failure_alert_sent, last_checked_ms, last_http_status, last_error, next_poll_ms, cached_seat_map_json`

func prefixedShowColumnsNoSeatMap(alias string) string {
	cols := strings.Split(showColumns, ", ")
	for i, c := range cols {
		if c == "cached_seat_map_json" {
			cols[i] = "''"
			continue
		}
		cols[i] = alias + "." + c
	}
	return strings.Join(cols, ", ")
}

type queryable interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

type scannable interface {
	Scan(dest ...any) error
}

func getWatchTx(ctx context.Context, q queryable, watchID string) (*model.Watch, error) {
	row := q.QueryRowContext(ctx, `SELECT `+watchColumns+` FROM watches WHERE id = ?`, watchID)
	return scanWatch(row)
}

func getShowTx(ctx context.Context, q queryable, showID string) (*model.TrackedShow, error) {
	row := q.QueryRowContext(ctx, `SELECT `+showColumns+` FROM tracked_shows WHERE show_id = ?`, showID)
	return scanShow(row)
}

func scanWatch(s scannable) (*model.Watch, error) {
	var w model.Watch
	var bestOnly, prio, baseline int
	var keysJSON, knownJSON, notifiedJSON string
	err := s.Scan(
		&w.ID, &w.ShowID, &w.MovieGroupKey,
		&w.Rules.MinAdjacent, &w.Rules.SkipFrontRows, &bestOnly,
		&w.Status, &prio, &keysJSON,
		&baseline, &knownJSON, &notifiedJSON,
		&w.CreatedAtMs, &w.UpdatedAtMs,
	)
	if err != nil {
		return nil, err
	}
	w.Rules.BestsellerOnly = bestOnly != 0
	w.Priority = prio != 0
	w.BaselineCaptured = baseline != 0
	w.LastAlertedBlockKeys, err = unmarshalStringSlice(keysJSON, "last_alerted_keys_json")
	if err != nil {
		return nil, err
	}
	w.KnownFreeSeatKeys, err = unmarshalStringSlice(knownJSON, "known_free_keys_json")
	if err != nil {
		return nil, err
	}
	w.NotifiedSeatKeys, err = unmarshalStringSlice(notifiedJSON, "notified_seat_keys_json")
	if err != nil {
		return nil, err
	}
	return &w, nil
}

func getShowtimeWatchTx(ctx context.Context, q queryable, id string) (*model.ShowtimeWatch, error) {
	row := q.QueryRowContext(ctx, `SELECT `+showtimeWatchColumns+` FROM showtime_watches WHERE id = ?`, id)
	return scanShowtimeWatch(row)
}

func scanShowtimeWatch(s scannable) (*model.ShowtimeWatch, error) {
	var sw model.ShowtimeWatch
	var baseline int
	var knownJSON, newShowsJSON string
	err := s.Scan(
		&sw.ID, &sw.Provider, &sw.MovieGroupKey, &sw.MovieTitle, &sw.MovieID, &sw.ContentID,
		&sw.City, &sw.CitySlug, &sw.CityID, &sw.VenueCode, &sw.VenueName, &sw.ShowDate,
		&knownJSON, &baseline, &newShowsJSON, &sw.Status,
		&sw.LastCheckedMs, &sw.LastError, &sw.NextPollMs, &sw.CreatedAtMs, &sw.UpdatedAtMs,
	)
	if err != nil {
		return nil, err
	}
	sw.BaselineCaptured = baseline != 0
	sw.KnownSessionIDs, err = unmarshalStringSlice(knownJSON, "known_session_ids_json")
	if err != nil {
		return nil, err
	}
	sw.NewShows, err = unmarshalStringSlice(newShowsJSON, "new_shows_json")
	if err != nil {
		return nil, err
	}
	return &sw, nil
}

func unmarshalStringSlice(raw, col string) ([]string, error) {
	var out []string
	if raw != "" {
		if err := json.Unmarshal([]byte(raw), &out); err != nil {
			return nil, fmt.Errorf("unmarshal %s: %w", col, err)
		}
	}
	if out == nil {
		out = []string{}
	}
	return out, nil
}

func cleanNonNilStrings(xs []string) []string {
	if len(xs) == 0 {
		return []string{}
	}
	seen := make(map[string]struct{}, len(xs))
	out := make([]string, 0, len(xs))
	for _, x := range xs {
		t := strings.TrimSpace(x)
		if t == "" {
			continue
		}
		if _, ok := seen[t]; ok {
			continue
		}
		seen[t] = struct{}{}
		out = append(out, t)
	}
	return out
}

func scanShow(s scannable) (*model.TrackedShow, error) {
	var sh model.TrackedShow
	var areaPricesJSON, seatMapJSON string
	var failureAlertSent int
	err := s.Scan(
		&sh.ShowID, &sh.Provider, &sh.MovieTitle, &sh.MovieID, &sh.ContentID,
		&sh.City, &sh.CitySlug, &sh.CityID, &sh.RegionCode,
		&sh.VenueName, &sh.VenueCode, &sh.SessionID,
		&sh.ProviderID, &sh.MovieCode, &sh.FormatCode, &sh.EncSessionID,
		&sh.ShowTimeMs, &sh.ShowDate, &sh.DateCode, &sh.Format, &sh.Language,
		&areaPricesJSON, &sh.ConsecutiveFailures, &failureAlertSent,
		&sh.LastCheckedMs, &sh.LastHttpStatus, &sh.LastError, &sh.NextPollMs, &seatMapJSON,
	)
	if err != nil {
		return nil, err
	}
	sh.FailureAlertSent = failureAlertSent != 0
	if areaPricesJSON != "" {
		if err := json.Unmarshal([]byte(areaPricesJSON), &sh.AreaPrices); err != nil {
			return nil, fmt.Errorf("unmarshal area_prices_json: %w", err)
		}
	}
	if sh.AreaPrices == nil {
		sh.AreaPrices = map[string]float64{}
	}
	if seatMapJSON != "" {
		var sm model.NormalizedSeatMap
		if err := json.Unmarshal([]byte(seatMapJSON), &sm); err != nil {
			return nil, fmt.Errorf("unmarshal cached_seat_map_json: %w", err)
		}
		sh.CachedSeatMap = &sm
	}
	return &sh, nil
}

func newWatchID() (string, error) {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("generate watch id: %w", err)
	}
	return "w_" + hex.EncodeToString(b[:]), nil
}

func newShowtimeWatchID() (string, error) {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("generate showtime watch id: %w", err)
	}
	return "sw_" + hex.EncodeToString(b[:]), nil
}

func marshalAreaPrices(m map[string]float64) (string, error) {
	if len(m) == 0 {
		return "{}", nil
	}
	b, err := json.Marshal(m)
	return string(b), err
}

func marshalStringSlice(xs []string) (string, error) {
	if len(xs) == 0 {
		return "[]", nil
	}
	b, err := json.Marshal(xs)
	return string(b), err
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
