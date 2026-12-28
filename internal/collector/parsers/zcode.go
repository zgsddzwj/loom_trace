package parsers

import (
	"bufio"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"loom_trace/internal/collector"
	"loom_trace/internal/model"
)

// ParseZCode reads ~/.zcode/cli/db/db.sqlite (model_usage + tool_usage tables)
// and fallback ~/.zcode/cli/rollout/model-io-*.jsonl.
// Verified schema: input_tokens INCLUDES cache_read/cache_write; output_tokens INCLUDES reasoning_tokens.
func ParseZCode(home string, cs *collector.CursorStore) ([]model.UsageEvent, []model.QuotaSnapshot, bool) {
	zRoot := filepath.Join(home, ".zcode", "cli")
	if st, err := os.Stat(zRoot); err != nil || !st.IsDir() {
		return nil, nil, false
	}

	var events []model.UsageEvent

	// 1. Primary: ~/.zcode/cli/db/db.sqlite
	dbPath := filepath.Join(zRoot, "db", "db.sqlite")
	if st, err := os.Stat(dbPath); err == nil && !st.IsDir() {
		modNS := st.ModTime().UnixNano()
		size := st.Size()
		if wst, err := os.Stat(dbPath + "-wal"); err == nil {
			if wst.ModTime().UnixNano() > modNS {
				modNS = wst.ModTime().UnixNano()
			}
			size += wst.Size()
		}
		key := "zcode-db:" + dbPath
		cur, hasCur := cs.Get(key)
		if !hasCur || cur.Size != size || cur.ModTimeNS != modNS {
			if db, cleanup, err := collector.OpenReadOnlySQLite(dbPath); err == nil {
				sinceTS := int64(0)
				if hasCur && cur.LastTS > 3600*1000 {
					sinceTS = cur.LastTS - 3600*1000
				}

				// Load tool_usage by turn_id to attribute tool & MCP names
				turnTools := make(map[string]map[string]int64)
				tRows, errT := db.Query(`SELECT turn_id, tool_name FROM tool_usage WHERE started_at >= ?`, sinceTS)
				if errT == nil {
					for tRows.Next() {
						var tid, tname sql.NullString
						if tRows.Scan(&tid, &tname) == nil && tid.String != "" && tname.String != "" {
							if _, ok := turnTools[tid.String]; !ok {
								turnTools[tid.String] = make(map[string]int64)
							}
							if isMCPToolName(tname.String) {
								turnTools[tid.String]["mcp:"+tname.String]++
							} else {
								turnTools[tid.String][tname.String]++
							}
						}
					}
					tRows.Close()
				}

				maxTS := cur.LastTS
				rows, errQ := db.Query(`
					SELECT id, turn_id, provider_id, model_id, started_at, completed_at,
					       tool_call_count, input_tokens, output_tokens, reasoning_tokens,
					       cache_creation_input_tokens, cache_read_input_tokens
					FROM model_usage
					WHERE started_at >= ?
					ORDER BY started_at ASC
				`, sinceTS)
				if errQ == nil {
					usedTurnTools := make(map[string]bool)
					for rows.Next() {
						var id, turnID, provID, modelID sql.NullString
						var startedAt, completedAt, toolCnt, inTok, outTok, reasTok, cwTok, crTok sql.NullInt64
						if rows.Scan(&id, &turnID, &provID, &modelID, &startedAt, &completedAt, &toolCnt, &inTok, &outTok, &reasTok, &cwTok, &crTok) != nil {
							continue
						}
						if startedAt.Int64 > maxTS {
							maxTS = startedAt.Int64
						}
						if inTok.Int64+outTok.Int64 <= 0 {
							continue
						}
						ts := parseFlexibleTime(completedAt.Int64)
						if ts == 0 {
							ts = parseFlexibleTime(startedAt.Int64)
						}
						dispModel, prov := model.NormalizeModelAndProvider(modelID.String, provID.String)
						cacheRead := clampZero(crTok.Int64)
						cacheWrite := clampZero(cwTok.Int64)
						uncachedIn := clampZero(inTok.Int64 - cacheRead - cacheWrite)
						reasoning := clampZero(reasTok.Int64)
						nonReasOut := clampZero(outTok.Int64 - reasoning)

						var tMap map[string]int64
						var mcpCnt int64
						tCount := clampZero(toolCnt.Int64)
						if turnID.String != "" && !usedTurnTools[turnID.String] {
							if m, ok := turnTools[turnID.String]; ok {
								tMap = m
								usedTurnTools[turnID.String] = true
								var sumAll int64
								for k, v := range m {
									sumAll += v
									if strings.HasPrefix(k, "mcp:") {
										mcpCnt += v
									}
								}
								if sumAll > tCount {
									tCount = sumAll
								}
							}
						}

						events = append(events, model.UsageEvent{
							EventID:             model.HashEventID("zcode", id.String),
							Timestamp:           ts,
							Harness:             "zcode",
							Provider:            prov,
							Model:               dispModel,
							RawModel:            modelID.String,
							UncachedInputTokens: uncachedIn,
							CacheReadTokens:     cacheRead,
							CacheWriteTokens:    cacheWrite,
							OutputTokens:        nonReasOut,
							ReasoningTokens:     reasoning,
							RequestCount:        1,
							ToolCalls:           tCount,
							MCPCalls:            mcpCnt,
							MCPTools:            tMap,
						})
					}
					rows.Close()
				}
				cleanup()
				cs.Set(key, collector.FileCursor{
					Size:      size,
					ModTimeNS: modNS,
					LastTS:    maxTS,
				})
			}
		}
		return events, nil, true
	}

	// 2. Fallback: rollout JSONL if db.sqlite does not exist
	rollouts, _ := filepath.Glob(filepath.Join(zRoot, "rollout", "model-io-*.jsonl"))
	for _, fpath := range rollouts {
		st, err := os.Stat(fpath)
		if err != nil {
			continue
		}
		key := "zcode-rollout:" + fpath
		if cur, ok := cs.Get(key); ok && cur.Size == st.Size() && cur.ModTimeNS == st.ModTime().UnixNano() {
			continue
		}
		f, err := os.Open(fpath)
		if err != nil {
			continue
		}
		br := bufio.NewReaderSize(f, 256*1024)
		for {
			lineBytes, err := br.ReadBytes('\n')
			if len(lineBytes) > 0 {
				var rec struct {
					RequestID   string `json:"requestId"`
					CompletedAt any    `json:"completedAt"`
					StartedAt   any    `json:"startedAt"`
					Model       struct {
						ModelID    string `json:"modelId"`
						ProviderID string `json:"providerId"`
					} `json:"model"`
					Response struct {
						Usage struct {
							InputTokens     int64 `json:"inputTokens"`
							OutputTokens    int64 `json:"outputTokens"`
							ReasoningTokens int64 `json:"reasoningTokens"`
							CachedInput     int64 `json:"cachedInputTokens"`
						} `json:"usage"`
					} `json:"response"`
				}
				if json.Unmarshal(lineBytes, &rec) == nil && rec.RequestID != "" && (rec.Response.Usage.InputTokens > 0 || rec.Response.Usage.OutputTokens > 0) {
					ts := parseFlexibleTime(rec.CompletedAt)
					if ts == 0 {
						ts = parseFlexibleTime(rec.StartedAt)
					}
					dispModel, prov := model.NormalizeModelAndProvider(rec.Model.ModelID, rec.Model.ProviderID)
					cr := clampZero(rec.Response.Usage.CachedInput)
					reas := clampZero(rec.Response.Usage.ReasoningTokens)
					events = append(events, model.UsageEvent{
						EventID:             model.HashEventID("zcode-rollout", rec.RequestID),
						Timestamp:           ts,
						Harness:             "zcode",
						Provider:            prov,
						Model:               dispModel,
						RawModel:            rec.Model.ModelID,
						UncachedInputTokens: clampZero(rec.Response.Usage.InputTokens - cr),
						CacheReadTokens:     cr,
						OutputTokens:        clampZero(rec.Response.Usage.OutputTokens - reas),
						ReasoningTokens:     reas,
						RequestCount:        1,
					})
				}
			}
			if err != nil {
				break
			}
		}
		_ = f.Close()
		cs.Set(key, collector.FileCursor{Size: st.Size(), ModTimeNS: st.ModTime().UnixNano()})
	}

	return events, nil, true
}
