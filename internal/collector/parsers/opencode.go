package parsers

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"loom_trace/internal/collector"
	"loom_trace/internal/model"
)

type opencodeMsgData struct {
	Role       string  `json:"role"`
	ModelID    string  `json:"modelID"`
	ProviderID string  `json:"providerID"`
	Cost       float64 `json:"cost"`
	Tokens     *struct {
		Input     int64 `json:"input"`
		Output    int64 `json:"output"`
		Reasoning int64 `json:"reasoning"`
		Cache     struct {
			Read  int64 `json:"read"`
			Write int64 `json:"write"`
		} `json:"cache"`
	} `json:"tokens"`
}

type opencodePartData struct {
	Type string `json:"type"`
	Tool string `json:"tool"`
}

// ParseOpenCode reads ~/.local/share/opencode/opencode.db safely via snapshot read-only SQLite.
// Verified schema: tokens.input is uncached; total = input + output + reasoning + cache.read + cache.write.
func ParseOpenCode(home string, cs *collector.CursorStore) ([]model.UsageEvent, []model.QuotaSnapshot, bool) {
	var candidates []string
	if env := strings.TrimSpace(os.Getenv("OPENCODE_DATA_DIR")); env != "" {
		candidates = append(candidates, filepath.Join(env, "opencode.db"))
	}
	candidates = append(candidates,
		filepath.Join(home, ".local", "share", "opencode", "opencode.db"),
	)
	if localApp := os.Getenv("LOCALAPPDATA"); localApp != "" {
		candidates = append(candidates, filepath.Join(localApp, "opencode", "opencode.db"))
	}

	detected := false
	var events []model.UsageEvent

	for _, dbPath := range candidates {
		st, err := os.Stat(dbPath)
		if err != nil || st.IsDir() {
			continue
		}
		detected = true

		// Check modification timestamp (including WAL file if present)
		modNS := st.ModTime().UnixNano()
		size := st.Size()
		if wst, err := os.Stat(dbPath + "-wal"); err == nil {
			if wst.ModTime().UnixNano() > modNS {
				modNS = wst.ModTime().UnixNano()
			}
			size += wst.Size()
		}

		key := "opencode:" + dbPath
		cur, hasCur := cs.Get(key)
		if hasCur && cur.Size == size && cur.ModTimeNS == modNS {
			continue
		}

		db, cleanup, err := collector.OpenReadOnlySQLite(dbPath)
		if err != nil {
			continue
		}

		sinceMS := int64(0)
		if hasCur && cur.LastTS > 3600*1000 {
			sinceMS = cur.LastTS - 3600*1000 // 1h overlap, server deduplicates by event_id
		}

		// Preload tool parts for messages >= sinceMS
		msgTools := make(map[string]map[string]int64)
		partRows, errP := db.Query(`SELECT message_id, data FROM part WHERE time_created >= ? AND data LIKE '%"type":"tool"%'`, sinceMS)
		if errP == nil {
			for partRows.Next() {
				var mid, pdata string
				if partRows.Scan(&mid, &pdata) == nil {
					var pd opencodePartData
					if json.Unmarshal([]byte(pdata), &pd) == nil && pd.Type == "tool" && pd.Tool != "" {
						if _, ok := msgTools[mid]; !ok {
							msgTools[mid] = make(map[string]int64)
						}
						if isMCPToolName(pd.Tool) {
							msgTools[mid]["mcp:"+pd.Tool]++
						} else {
							msgTools[mid][pd.Tool]++
						}
					}
				}
			}
			partRows.Close()
		}

		maxMS := cur.LastTS
		rows, errQ := db.Query(`SELECT id, time_created, data FROM message WHERE time_created >= ? ORDER BY time_created ASC`, sinceMS)
		if errQ == nil {
			for rows.Next() {
				var id string
				var timeCreated int64
				var dataStr string
				if rows.Scan(&id, &timeCreated, &dataStr) != nil {
					continue
				}
				if timeCreated > maxMS {
					maxMS = timeCreated
				}
				var md opencodeMsgData
				if json.Unmarshal([]byte(dataStr), &md) != nil || md.Tokens == nil {
					continue
				}
				t := md.Tokens
				if t.Input+t.Output+t.Reasoning+t.Cache.Read+t.Cache.Write <= 0 {
					continue
				}
				ts := timeCreated
				if ts > 1e12 {
					ts = ts / 1000
				}
				dispModel, prov := model.NormalizeModelAndProvider(md.ModelID, md.ProviderID)

				var toolCalls, mcpCalls int64
				tMap := msgTools[id]
				for k, v := range tMap {
					toolCalls += v
					if strings.HasPrefix(k, "mcp:") {
						mcpCalls += v
					}
				}

				events = append(events, model.UsageEvent{
					EventID:             model.HashEventID("opencode", id),
					Timestamp:           ts,
					Harness:             "opencode",
					Provider:            prov,
					Model:               dispModel,
					RawModel:            md.ModelID,
					UncachedInputTokens: clampZero(t.Input),
					CacheReadTokens:     clampZero(t.Cache.Read),
					CacheWriteTokens:    clampZero(t.Cache.Write),
					OutputTokens:        clampZero(t.Output),
					ReasoningTokens:     clampZero(t.Reasoning),
					RequestCount:        1,
					ToolCalls:           toolCalls,
					MCPCalls:            mcpCalls,
					MCPTools:            tMap,
					CostUSD:             md.Cost,
				})
			}
			rows.Close()
		}
		cleanup()

		cs.Set(key, collector.FileCursor{
			Size:      size,
			ModTimeNS: modNS,
			LastTS:    maxMS,
		})
	}
	return events, nil, detected
}
