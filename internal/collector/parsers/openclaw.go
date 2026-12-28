package parsers

import (
	"bufio"
	"database/sql"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/klauspost/compress/zstd"

	"loom_trace/internal/collector"
	"loom_trace/internal/model"
)

type openclawEvent struct {
	Type      string `json:"type"`
	ID        string `json:"id"`
	Timestamp any    `json:"timestamp"`
	Message   *struct {
		Role     string          `json:"role"`
		Provider string          `json:"provider"`
		Model    string          `json:"model"`
		Content  json.RawMessage `json:"content"`
		Usage    *struct {
			Input           int64 `json:"input"`
			Output          int64 `json:"output"`
			CacheRead       int64 `json:"cacheRead"`
			CacheWrite      int64 `json:"cacheWrite"`
			ReasoningTokens int64 `json:"reasoningTokens"`
			Cost            *struct {
				Total float64 `json:"total"`
			} `json:"cost"`
		} `json:"usage"`
	} `json:"message"`
}

// ParseOpenClaw reads ~/.openclaw/agents/*/agent/openclaw-agent.sqlite (both event_json and zstd event_zstd)
// and fallback sessions/*.jsonl / *.jsonl*.zst.
// Verified schema: input is uncached; output INCLUDES reasoningTokens.
func ParseOpenClaw(home string, cs *collector.CursorStore) ([]model.UsageEvent, []model.QuotaSnapshot, bool) {
	agentsDir := filepath.Join(home, ".openclaw", "agents")
	if st, err := os.Stat(agentsDir); err != nil || !st.IsDir() {
		return nil, nil, false
	}

	zdec, _ := zstd.NewReader(nil)
	defer func() {
		if zdec != nil {
			zdec.Close()
		}
	}()

	var events []model.UsageEvent

	// 1. Primary source: openclaw-agent.sqlite per agent
	dbFiles, _ := filepath.Glob(filepath.Join(agentsDir, "*", "agent", "openclaw-agent.sqlite"))
	for _, dbPath := range dbFiles {
		st, err := os.Stat(dbPath)
		if err != nil {
			continue
		}
		modNS := st.ModTime().UnixNano()
		size := st.Size()
		if wst, err := os.Stat(dbPath + "-wal"); err == nil {
			if wst.ModTime().UnixNano() > modNS {
				modNS = wst.ModTime().UnixNano()
			}
			size += wst.Size()
		}

		key := "openclaw-db:" + dbPath
		cur, hasCur := cs.Get(key)
		if hasCur && cur.Size == size && cur.ModTimeNS == modNS {
			continue
		}

		db, cleanup, err := collector.OpenReadOnlySQLite(dbPath)
		if err != nil {
			continue
		}

		// Use rowid watermark for super-fast incremental sync
		lastRowID := cur.LastSeq
		rows, errQ := db.Query(
			`SELECT rowid, session_id, event_json, event_zstd, created_at FROM transcript_events WHERE rowid > ? ORDER BY rowid ASC`,
			lastRowID,
		)
		maxRowID := lastRowID
		if errQ == nil {
			for rows.Next() {
				var rowid int64
				var sessID string
				var evJSON sql.NullString
				var evZstd []byte
				var createdAt sql.NullInt64
				if rows.Scan(&rowid, &sessID, &evJSON, &evZstd, &createdAt) != nil {
					continue
				}
				if rowid > maxRowID {
					maxRowID = rowid
				}
				var raw []byte
				if evJSON.Valid && evJSON.String != "" {
					raw = []byte(evJSON.String)
				} else if len(evZstd) > 0 && zdec != nil {
					if dec, err := zdec.DecodeAll(evZstd, nil); err == nil {
						raw = dec
					}
				}
				if len(raw) == 0 {
					continue
				}
				if ev, ok := decodeOpenClawJSON(raw, sessID, createdAt.Int64); ok {
					events = append(events, ev)
				}
			}
			rows.Close()
		}
		cleanup()

		cs.Set(key, collector.FileCursor{
			Size:      size,
			ModTimeNS: modNS,
			LastSeq:   maxRowID,
		})
	}

	// 2. Fallback: live .jsonl or archived .zst session files
	sessFiles, _ := filepath.Glob(filepath.Join(agentsDir, "*", "sessions", "*"))
	for _, fpath := range sessFiles {
		low := strings.ToLower(fpath)
		if !strings.HasSuffix(low, ".jsonl") && !strings.HasSuffix(low, ".zst") {
			continue
		}
		st, err := os.Stat(fpath)
		if err != nil || st.IsDir() {
			continue
		}
		key := "openclaw-file:" + fpath
		if cur, ok := cs.Get(key); ok && cur.Size == st.Size() && cur.ModTimeNS == st.ModTime().UnixNano() {
			continue
		}

		f, err := os.Open(fpath)
		if err != nil {
			continue
		}
		var r io.Reader = f
		var zr *zstd.Decoder
		if strings.HasSuffix(low, ".zst") {
			zr, err = zstd.NewReader(f)
			if err != nil {
				_ = f.Close()
				continue
			}
			r = zr
		}
		sessName := filepath.Base(fpath)
		br := bufio.NewReaderSize(r, 256*1024)
		for {
			lineBytes, err := br.ReadBytes('\n')
			if len(lineBytes) > 0 {
				if ev, ok := decodeOpenClawJSON(lineBytes, sessName, st.ModTime().Unix()); ok {
					events = append(events, ev)
				}
			}
			if err != nil {
				break
			}
		}
		if zr != nil {
			zr.Close()
		}
		_ = f.Close()

		cs.Set(key, collector.FileCursor{
			Size:      st.Size(),
			ModTimeNS: st.ModTime().UnixNano(),
		})
	}

	return events, nil, true
}

func decodeOpenClawJSON(raw []byte, sessID string, fallbackTS int64) (model.UsageEvent, bool) {
	var rec openclawEvent
	if json.Unmarshal(raw, &rec) != nil || rec.Message == nil || rec.Message.Usage == nil {
		return model.UsageEvent{}, false
	}
	if rec.Message.Role != "" && rec.Message.Role != "assistant" {
		return model.UsageEvent{}, false
	}
	u := rec.Message.Usage
	if u.Input+u.Output+u.CacheRead+u.CacheWrite <= 0 {
		return model.UsageEvent{}, false
	}

	ts := parseFlexibleTime(rec.Timestamp)
	if ts == 0 {
		ts = parseFlexibleTime(fallbackTS)
	}
	dispModel, prov := model.NormalizeModelAndProvider(rec.Message.Model, rec.Message.Provider)

	var toolCalls, mcpCalls int64
	toolMap := make(map[string]int64)
	if len(rec.Message.Content) > 0 && rec.Message.Content[0] == '[' {
		var blocks []struct {
			Type string `json:"type"`
			Name string `json:"name"`
		}
		if json.Unmarshal(rec.Message.Content, &blocks) == nil {
			for _, b := range blocks {
				if (b.Type == "toolCall" || b.Type == "tool_use") && b.Name != "" {
					toolCalls++
					if isMCPToolName(b.Name) {
						mcpCalls++
						toolMap["mcp:"+b.Name]++
					} else {
						toolMap[b.Name]++
					}
				}
			}
		}
	}

	costUSD := 0.0
	if u.Cost != nil && u.Cost.Total > 0 {
		costUSD = u.Cost.Total
	}
	reasoning := clampZero(u.ReasoningTokens)
	nonReasoningOut := clampZero(u.Output - reasoning)

	dedupKey := rec.ID
	if dedupKey == "" {
		dedupKey = sessID + ":" + string(raw[:min(64, len(raw))])
	}

	return model.UsageEvent{
		EventID:             model.HashEventID("openclaw", sessID, dedupKey),
		Timestamp:           ts,
		Harness:             "openclaw",
		Provider:            prov,
		Model:               dispModel,
		RawModel:            rec.Message.Model,
		UncachedInputTokens: clampZero(u.Input),
		CacheReadTokens:     clampZero(u.CacheRead),
		CacheWriteTokens:    clampZero(u.CacheWrite),
		OutputTokens:        nonReasoningOut,
		ReasoningTokens:     reasoning,
		RequestCount:        1,
		ToolCalls:           toolCalls,
		MCPCalls:            mcpCalls,
		MCPTools:            toolMap,
		CostUSD:             costUSD,
	}, true
}
