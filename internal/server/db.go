package server

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"loom_trace/internal/model"

	_ "modernc.org/sqlite"
)

type Store struct {
	db     *sql.DB
	dbPath string
	mu     sync.Mutex
}

func OpenStore(dataDir string) (*Store, error) {
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, fmt.Errorf("mkdir data dir: %w", err)
	}
	dbPath := filepath.Join(dataDir, "loom_trace.db")
	dsn := fmt.Sprintf("file:%s?_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_pragma=busy_timeout(5000)&_pragma=cache_size(-4000)&_pragma=temp_store(FILE)&_pragma=foreign_keys(ON)", filepath.ToSlash(dbPath))
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	db.SetMaxOpenConns(4)
	db.SetMaxIdleConns(2)

	s := &Store{db: db, dbPath: dbPath}
	if err := s.migrate(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() error {
	return s.db.Close()
}

func (s *Store) DBSizeKB() int64 {
	st, err := os.Stat(s.dbPath)
	if err != nil {
		return 0
	}
	return st.Size() / 1024
}

func (s *Store) migrate() error {
	ddl := []string{
		`CREATE TABLE IF NOT EXISTS devices (
			id TEXT PRIMARY KEY,
			name TEXT NOT NULL,
			hostname TEXT NOT NULL,
			os TEXT NOT NULL,
			arch TEXT NOT NULL,
			token_hash TEXT UNIQUE NOT NULL,
			harnesses_json TEXT NOT NULL DEFAULT '[]',
			agent_version TEXT NOT NULL DEFAULT '',
			last_seen_at INTEGER NOT NULL DEFAULT 0,
			last_sync_events INTEGER NOT NULL DEFAULT 0,
			total_events INTEGER NOT NULL DEFAULT 0,
			created_at INTEGER NOT NULL,
			revoked INTEGER NOT NULL DEFAULT 0
		);`,
		`CREATE TABLE IF NOT EXISTS pair_codes (
			code TEXT PRIMARY KEY,
			device_hint TEXT NOT NULL DEFAULT '',
			status TEXT NOT NULL DEFAULT 'ready',
			device_token TEXT NOT NULL DEFAULT '',
			device_id TEXT NOT NULL DEFAULT '',
			expires_at INTEGER NOT NULL,
			created_at INTEGER NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS ingest_dedup (
			event_id TEXT PRIMARY KEY,
			hour_ts INTEGER NOT NULL,
			ingested_at INTEGER NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_dedup_ingested ON ingest_dedup(ingested_at);`,
		`CREATE TABLE IF NOT EXISTS usage_hourly (
			hour_ts INTEGER NOT NULL,
			device_id TEXT NOT NULL,
			harness TEXT NOT NULL,
			provider TEXT NOT NULL,
			model TEXT NOT NULL,
			is_estimated INTEGER NOT NULL DEFAULT 0,
			uncached_input_tokens INTEGER NOT NULL DEFAULT 0,
			cache_read_tokens INTEGER NOT NULL DEFAULT 0,
			cache_write_tokens INTEGER NOT NULL DEFAULT 0,
			output_tokens INTEGER NOT NULL DEFAULT 0,
			reasoning_tokens INTEGER NOT NULL DEFAULT 0,
			request_count INTEGER NOT NULL DEFAULT 0,
			tool_calls INTEGER NOT NULL DEFAULT 0,
			mcp_calls INTEGER NOT NULL DEFAULT 0,
			cost_usd REAL NOT NULL DEFAULT 0,
			PRIMARY KEY (hour_ts, device_id, harness, model, is_estimated)
		);`,
		`CREATE INDEX IF NOT EXISTS idx_usage_hourly_ts ON usage_hourly(hour_ts);`,
		`CREATE INDEX IF NOT EXISTS idx_usage_hourly_harness ON usage_hourly(harness);`,
		`CREATE INDEX IF NOT EXISTS idx_usage_hourly_model ON usage_hourly(model);`,
		`CREATE TABLE IF NOT EXISTS tool_hourly (
			hour_ts INTEGER NOT NULL,
			device_id TEXT NOT NULL,
			harness TEXT NOT NULL,
			model TEXT NOT NULL,
			tool_name TEXT NOT NULL,
			is_mcp INTEGER NOT NULL DEFAULT 0,
			call_count INTEGER NOT NULL DEFAULT 0,
			PRIMARY KEY (hour_ts, device_id, harness, model, tool_name, is_mcp)
		);`,
		`CREATE INDEX IF NOT EXISTS idx_tool_hourly_ts ON tool_hourly(hour_ts);`,
		`CREATE TABLE IF NOT EXISTS quota_snapshots (
			id TEXT PRIMARY KEY,
			device_id TEXT NOT NULL,
			provider TEXT NOT NULL,
			group_label TEXT NOT NULL,
			plan_badge TEXT NOT NULL,
			short_label TEXT NOT NULL,
			short_used_pct REAL NOT NULL,
			short_reset_at INTEGER NOT NULL DEFAULT 0,
			long_label TEXT NOT NULL,
			long_used_pct REAL NOT NULL,
			long_reset_at INTEGER NOT NULL DEFAULT 0,
			source TEXT NOT NULL,
			updated_at INTEGER NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS quota_rules (
			id TEXT PRIMARY KEY,
			title TEXT NOT NULL,
			harness_filter TEXT NOT NULL DEFAULT '',
			model_filter TEXT NOT NULL DEFAULT '',
			plan_badge TEXT NOT NULL DEFAULT 'Plan',
			short_window_hours INTEGER NOT NULL DEFAULT 5,
			short_token_limit INTEGER NOT NULL DEFAULT 0,
			long_window_hours INTEGER NOT NULL DEFAULT 168,
			long_token_limit INTEGER NOT NULL DEFAULT 0,
			enabled INTEGER NOT NULL DEFAULT 1,
			updated_at INTEGER NOT NULL
		);`,
	}
	for _, stmt := range ddl {
		if _, err := s.db.Exec(stmt); err != nil {
			return fmt.Errorf("migrate stmt failed: %w", err)
		}
	}
	return nil
}

func HashSecret(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func randomHex(nBytes int) string {
	b := make([]byte, nBytes)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func randomPairCode() string {
	const alphabet = "23456789ABCDEFGHJKLMNPQRSTUVWXYZ"
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	out := make([]byte, 6)
	for i := range out {
		out[i] = alphabet[int(b[i])%len(alphabet)]
	}
	return string(out)
}

// CreateAdminPairCode generates a 6-character code ready to be claimed by --pair CODE.
func (s *Store) CreateAdminPairCode(hint string) (string, int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().Unix()
	exp := now + 1800 // 30 minutes
	_, _ = s.db.Exec(`DELETE FROM pair_codes WHERE expires_at < ?`, now-3600)
	code := randomPairCode()
	_, err := s.db.Exec(
		`INSERT INTO pair_codes(code, device_hint, status, expires_at, created_at) VALUES (?, ?, 'ready', ?, ?)`,
		code, strings.TrimSpace(hint), exp, now,
	)
	return code, exp, err
}

// RequestDevicePairCode creates a pending code initiated by an agent (OAuth device flow).
func (s *Store) RequestDevicePairCode(hint string) (string, int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().Unix()
	exp := now + 900 // 15 minutes
	_, _ = s.db.Exec(`DELETE FROM pair_codes WHERE expires_at < ?`, now-3600)
	code := randomPairCode()
	_, err := s.db.Exec(
		`INSERT INTO pair_codes(code, device_hint, status, expires_at, created_at) VALUES (?, ?, 'pending', ?, ?)`,
		code, strings.TrimSpace(hint), exp, now,
	)
	return code, exp, err
}

// ApproveDevicePairCode marks a pending code as approved so the polling agent can claim it.
func (s *Store) ApproveDevicePairCode(code string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	code = strings.ToUpper(strings.TrimSpace(strings.ReplaceAll(code, "-", "")))
	now := time.Now().Unix()
	res, err := s.db.Exec(
		`UPDATE pair_codes SET status='ready' WHERE code=? AND status='pending' AND expires_at >= ?`,
		code, now,
	)
	if err != nil {
		return err
	}
	aff, _ := res.RowsAffected()
	if aff == 0 {
		return fmt.Errorf("配对码无效或已过期")
	}
	return nil
}

// ClaimPairCode exchanges a ready pairing code for a persistent device_id and device_token.
func (s *Store) ClaimPairCode(code, name, hostname, osName, arch, agentVersion string) (deviceID, deviceToken string, status string, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	code = strings.ToUpper(strings.TrimSpace(strings.ReplaceAll(code, "-", "")))
	now := time.Now().Unix()

	var curStatus, hint, existingToken, existingDevID string
	var expiresAt int64
	err = s.db.QueryRow(
		`SELECT status, device_hint, device_token, device_id, expires_at FROM pair_codes WHERE code=?`,
		code,
	).Scan(&curStatus, &hint, &existingToken, &existingDevID, &expiresAt)
	if err == sql.ErrNoRows {
		return "", "", "invalid", fmt.Errorf("配对码不存在")
	}
	if err != nil {
		return "", "", "error", err
	}
	if expiresAt < now {
		return "", "", "expired", fmt.Errorf("配对码已过期")
	}
	if curStatus == "pending" {
		return "", "", "pending", nil
	}
	if curStatus == "claimed" && existingToken != "" {
		return existingDevID, existingToken, "claimed", nil
	}
	if curStatus != "ready" {
		return "", "", curStatus, fmt.Errorf("配对码状态不可用: %s", curStatus)
	}

	devName := strings.TrimSpace(name)
	if devName == "" {
		devName = strings.TrimSpace(hint)
	}
	if devName == "" {
		devName = hostname
	}
	if devName == "" {
		devName = fmt.Sprintf("%s-%s", osName, arch)
	}

	// Reuse device ID if same hostname + os already exists and not revoked, else create new
	deviceToken = "lt_" + randomHex(24)
	tokenHash := HashSecret(deviceToken)

	var matchID string
	errLookup := s.db.QueryRow(
		`SELECT id FROM devices WHERE hostname=? AND os=? AND revoked=0 LIMIT 1`,
		hostname, osName,
	).Scan(&matchID)

	if errLookup == nil && matchID != "" {
		deviceID = matchID
		_, err = s.db.Exec(
			`UPDATE devices SET name=?, arch=?, token_hash=?, agent_version=?, last_seen_at=? WHERE id=?`,
			devName, arch, tokenHash, agentVersion, now, deviceID,
		)
	} else {
		deviceID = "dev_" + randomHex(8)
		_, err = s.db.Exec(
			`INSERT INTO devices(id, name, hostname, os, arch, token_hash, harnesses_json, agent_version, last_seen_at, created_at)
			 VALUES (?, ?, ?, ?, ?, ?, '[]', ?, ?, ?)`,
			deviceID, devName, hostname, osName, arch, tokenHash, agentVersion, now, now,
		)
	}
	if err != nil {
		return "", "", "error", err
	}

	_, err = s.db.Exec(
		`UPDATE pair_codes SET status='claimed', device_id=?, device_token=? WHERE code=?`,
		deviceID, deviceToken, code,
	)
	if err != nil {
		return "", "", "error", err
	}
	return deviceID, deviceToken, "claimed", nil
}

// AuthDevice resolves a Bearer device token to its device ID.
func (s *Store) AuthDevice(token string) (string, error) {
	if token == "" {
		return "", fmt.Errorf("missing token")
	}
	var id string
	err := s.db.QueryRow(
		`SELECT id FROM devices WHERE token_hash=? AND revoked=0`,
		HashSecret(token),
	).Scan(&id)
	if err != nil {
		return "", err
	}
	return id, nil
}

// ListDevices returns all active devices.
func (s *Store) ListDevices() ([]model.DeviceInfo, error) {
	rows, err := s.db.Query(
		`SELECT id, name, hostname, os, arch, harnesses_json, agent_version, last_seen_at, last_sync_events, total_events, created_at
		 FROM devices WHERE revoked=0 ORDER BY last_seen_at DESC, created_at DESC`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	now := time.Now().Unix()
	out := make([]model.DeviceInfo, 0)
	for rows.Next() {
		var d model.DeviceInfo
		var hJSON string
		if err := rows.Scan(&d.ID, &d.Name, &d.Hostname, &d.OS, &d.Arch, &hJSON, &d.AgentVersion, &d.LastSeenAt, &d.LastSyncEvents, &d.TotalEvents, &d.CreatedAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(hJSON), &d.Harnesses)
		if d.Harnesses == nil {
			d.Harnesses = []string{}
		}
		d.Online = d.LastSeenAt > 0 && (now-d.LastSeenAt) < 900 // online if synced within 15m
		out = append(out, d)
	}
	return out, rows.Err()
}

// DeleteDevice revokes a device so it can no longer ingest (preserves historical usage or removes device).
func (s *Store) DeleteDevice(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec(`UPDATE devices SET revoked=1 WHERE id=?`, id)
	return err
}

// RenameDevice updates a device display name.
func (s *Store) RenameDevice(id, name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec(`UPDATE devices SET name=? WHERE id=? AND revoked=0`, strings.TrimSpace(name), id)
	return err
}

// IngestBatch idempotently ingests a batch of usage events and quota snapshots for a device.
func (s *Store) IngestBatch(deviceID string, req model.IngestRequest) (model.IngestResponse, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now().Unix()
	tx, err := s.db.Begin()
	if err != nil {
		return model.IngestResponse{}, err
	}
	defer func() { _ = tx.Rollback() }()

	stmtDedup, err := tx.Prepare(`INSERT OR IGNORE INTO ingest_dedup(event_id, hour_ts, ingested_at) VALUES (?, ?, ?)`)
	if err != nil {
		return model.IngestResponse{}, err
	}
	defer stmtDedup.Close()

	stmtHourly, err := tx.Prepare(`
		INSERT INTO usage_hourly(
			hour_ts, device_id, harness, provider, model, is_estimated,
			uncached_input_tokens, cache_read_tokens, cache_write_tokens,
			output_tokens, reasoning_tokens, request_count, tool_calls, mcp_calls, cost_usd
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(hour_ts, device_id, harness, model, is_estimated) DO UPDATE SET
			uncached_input_tokens = uncached_input_tokens + excluded.uncached_input_tokens,
			cache_read_tokens     = cache_read_tokens + excluded.cache_read_tokens,
			cache_write_tokens    = cache_write_tokens + excluded.cache_write_tokens,
			output_tokens         = output_tokens + excluded.output_tokens,
			reasoning_tokens      = reasoning_tokens + excluded.reasoning_tokens,
			request_count         = request_count + excluded.request_count,
			tool_calls            = tool_calls + excluded.tool_calls,
			mcp_calls             = mcp_calls + excluded.mcp_calls,
			cost_usd              = cost_usd + excluded.cost_usd
	`)
	if err != nil {
		return model.IngestResponse{}, err
	}
	defer stmtHourly.Close()

	stmtTool, err := tx.Prepare(`
		INSERT INTO tool_hourly(hour_ts, device_id, harness, model, tool_name, is_mcp, call_count)
		VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(hour_ts, device_id, harness, model, tool_name, is_mcp) DO UPDATE SET
			call_count = call_count + excluded.call_count
	`)
	if err != nil {
		return model.IngestResponse{}, err
	}
	defer stmtTool.Close()

	accepted := 0
	deduped := 0

	for _, ev := range req.Events {
		if ev.EventID == "" || ev.Timestamp <= 0 {
			continue
		}
		if ev.TotalTokens() <= 0 && ev.RequestCount <= 0 && ev.ToolCalls <= 0 && ev.MCPCalls <= 0 {
			continue
		}
		// Clamp negatives defensively
		if ev.UncachedInputTokens < 0 {
			ev.UncachedInputTokens = 0
		}
		if ev.CacheReadTokens < 0 {
			ev.CacheReadTokens = 0
		}
		if ev.CacheWriteTokens < 0 {
			ev.CacheWriteTokens = 0
		}
		if ev.OutputTokens < 0 {
			ev.OutputTokens = 0
		}
		if ev.ReasoningTokens < 0 {
			ev.ReasoningTokens = 0
		}
		if ev.RequestCount <= 0 {
			ev.RequestCount = 1
		}

		displayModel, provider := model.NormalizeModelAndProvider(ev.Model, ev.Provider)
		if ev.RawModel != "" && ev.Model == "" {
			displayModel, provider = model.NormalizeModelAndProvider(ev.RawModel, ev.Provider)
		}
		cost := ev.CostUSD
		if cost <= 0 {
			cost = model.EstimateCostUSD(displayModel, ev.UncachedInputTokens, ev.CacheReadTokens, ev.CacheWriteTokens, ev.OutputTokens, ev.ReasoningTokens)
		}

		hourTS := ev.Timestamp - (ev.Timestamp % 3600)
		res, err := stmtDedup.Exec(ev.EventID, hourTS, now)
		if err != nil {
			return model.IngestResponse{}, err
		}
		aff, _ := res.RowsAffected()
		if aff == 0 {
			deduped++
			continue
		}
		accepted++

		estInt := 0
		if ev.IsEstimated {
			estInt = 1
		}
		if _, err := stmtHourly.Exec(
			hourTS, deviceID, strings.ToLower(strings.TrimSpace(ev.Harness)), provider, displayModel, estInt,
			ev.UncachedInputTokens, ev.CacheReadTokens, ev.CacheWriteTokens,
			ev.OutputTokens, ev.ReasoningTokens, ev.RequestCount, ev.ToolCalls, ev.MCPCalls, cost,
		); err != nil {
			return model.IngestResponse{}, err
		}

		for tName, cnt := range ev.MCPTools {
			if cnt <= 0 || tName == "" {
				continue
			}
			isMCP := 0
			cleanName := tName
			if strings.HasPrefix(tName, "mcp:") {
				isMCP = 1
				cleanName = strings.TrimPrefix(tName, "mcp:")
			} else if strings.HasPrefix(strings.ToLower(tName), "mcp__") || strings.Contains(strings.ToLower(tName), "mcp") {
				isMCP = 1
			}
			if _, err := stmtTool.Exec(hourTS, deviceID, strings.ToLower(strings.TrimSpace(ev.Harness)), displayModel, cleanName, isMCP, cnt); err != nil {
				return model.IngestResponse{}, err
			}
		}
	}

	// Upsert reported quota snapshots
	if len(req.Quotas) > 0 {
		stmtQ, err := tx.Prepare(`
			INSERT INTO quota_snapshots(
				id, device_id, provider, group_label, plan_badge,
				short_label, short_used_pct, short_reset_at,
				long_label, long_used_pct, long_reset_at, source, updated_at
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(id) DO UPDATE SET
				plan_badge=excluded.plan_badge,
				short_label=excluded.short_label,
				short_used_pct=excluded.short_used_pct,
				short_reset_at=excluded.short_reset_at,
				long_label=excluded.long_label,
				long_used_pct=excluded.long_used_pct,
				long_reset_at=excluded.long_reset_at,
				source=excluded.source,
				updated_at=excluded.updated_at
		`)
		if err != nil {
			return model.IngestResponse{}, err
		}
		defer stmtQ.Close()
		for _, q := range req.Quotas {
			qid := q.ID
			if qid == "" {
				qid = model.HashEventID(deviceID, q.Provider, q.GroupLabel)
			}
			upd := q.UpdatedAt
			if upd == 0 {
				upd = now
			}
			if _, err := stmtQ.Exec(
				qid, deviceID, q.Provider, q.GroupLabel, q.PlanBadge,
				q.ShortLabel, q.ShortUsedPct, q.ShortResetAt,
				q.LongLabel, q.LongUsedPct, q.LongResetAt, q.Source, upd,
			); err != nil {
				return model.IngestResponse{}, err
			}
		}
	}

	// Update device heartbeat & harnesses
	hJSON := ""
	if len(req.HarnessesDetected) > 0 {
		b, _ := json.Marshal(req.HarnessesDetected)
		hJSON = string(b)
	}
	if hJSON != "" {
		_, err = tx.Exec(
			`UPDATE devices SET last_seen_at=?, last_sync_events=?, total_events=total_events+?, harnesses_json=?, agent_version=CASE WHEN ?!='' THEN ? ELSE agent_version END WHERE id=?`,
			now, accepted, accepted, hJSON, req.AgentVersion, req.AgentVersion, deviceID,
		)
	} else {
		_, err = tx.Exec(
			`UPDATE devices SET last_seen_at=?, last_sync_events=?, total_events=total_events+?, agent_version=CASE WHEN ?!='' THEN ? ELSE agent_version END WHERE id=?`,
			now, accepted, accepted, req.AgentVersion, req.AgentVersion, deviceID,
		)
	}
	if err != nil {
		return model.IngestResponse{}, err
	}

	if err := tx.Commit(); err != nil {
		return model.IngestResponse{}, err
	}

	var totalStored int64
	_ = s.db.QueryRow(`SELECT COALESCE(SUM(request_count), 0) FROM usage_hourly`).Scan(&totalStored)
	return model.IngestResponse{
		Accepted:     accepted,
		Deduplicated: deduped,
		TotalStored:  totalStored,
	}, nil
}

// Quota rules CRUD
func (s *Store) ListQuotaRules() ([]model.QuotaRule, error) {
	rows, err := s.db.Query(
		`SELECT id, title, harness_filter, model_filter, plan_badge, short_window_hours, short_token_limit, long_window_hours, long_token_limit, enabled, updated_at
		 FROM quota_rules ORDER BY updated_at DESC`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]model.QuotaRule, 0)
	for rows.Next() {
		var r model.QuotaRule
		var en int
		if err := rows.Scan(&r.ID, &r.Title, &r.HarnessFilter, &r.ModelFilter, &r.PlanBadge, &r.ShortWindowHours, &r.ShortTokenLimit, &r.LongWindowHours, &r.LongTokenLimit, &en, &r.UpdatedAt); err != nil {
			return nil, err
		}
		r.Enabled = en == 1
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) UpsertQuotaRule(r model.QuotaRule) (model.QuotaRule, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if r.ID == "" {
		r.ID = "qr_" + randomHex(6)
	}
	if r.ShortWindowHours <= 0 {
		r.ShortWindowHours = 5
	}
	if r.LongWindowHours <= 0 {
		r.LongWindowHours = 168
	}
	if r.PlanBadge == "" {
		r.PlanBadge = "Plan"
	}
	r.UpdatedAt = time.Now().Unix()
	en := 0
	if r.Enabled {
		en = 1
	}
	_, err := s.db.Exec(
		`INSERT INTO quota_rules(id, title, harness_filter, model_filter, plan_badge, short_window_hours, short_token_limit, long_window_hours, long_token_limit, enabled, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT(id) DO UPDATE SET
			title=excluded.title, harness_filter=excluded.harness_filter, model_filter=excluded.model_filter,
			plan_badge=excluded.plan_badge, short_window_hours=excluded.short_window_hours,
			short_token_limit=excluded.short_token_limit, long_window_hours=excluded.long_window_hours,
			long_token_limit=excluded.long_token_limit, enabled=excluded.enabled, updated_at=excluded.updated_at`,
		r.ID, r.Title, strings.ToLower(strings.TrimSpace(r.HarnessFilter)), strings.TrimSpace(r.ModelFilter),
		r.PlanBadge, r.ShortWindowHours, r.ShortTokenLimit, r.LongWindowHours, r.LongTokenLimit, en, r.UpdatedAt,
	)
	return r, err
}

func (s *Store) DeleteQuotaRule(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec(`DELETE FROM quota_rules WHERE id=?`, id)
	return err
}
