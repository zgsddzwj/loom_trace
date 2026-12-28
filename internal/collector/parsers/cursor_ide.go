package parsers

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"loom_trace/internal/collector"
	"loom_trace/internal/model"
)

// ParseCursorIDE reads Cursor's globalStorage/state.vscdb cursorDiskKV bubbles when token counts are recorded.
func ParseCursorIDE(home string, cs *collector.CursorStore) ([]model.UsageEvent, []model.QuotaSnapshot, bool) {
	detected := false
	var events []model.UsageEvent

	for _, root := range ideConfigRoots(home) {
		dbPath := filepath.Join(root, "Cursor", "User", "globalStorage", "state.vscdb")
		st, err := os.Stat(dbPath)
		if err != nil || st.IsDir() {
			continue
		}
		detected = true
		modNS := st.ModTime().UnixNano()
		size := st.Size()
		key := "cursor-vscdb:" + dbPath
		if cur, ok := cs.Get(key); ok && cur.Size == size && cur.ModTimeNS == modNS {
			continue
		}

		db, cleanup, err := collector.OpenReadOnlySQLite(dbPath)
		if err != nil {
			continue
		}
		// Check if cursorDiskKV table exists
		var tName string
		if db.QueryRow(`SELECT name FROM sqlite_master WHERE type='table' AND name='cursorDiskKV'`).Scan(&tName) == nil {
			rows, errQ := db.Query(`SELECT key, value FROM cursorDiskKV WHERE key LIKE 'bubbleId:%'`)
			if errQ == nil {
				for rows.Next() {
					var k, v string
					if rows.Scan(&k, &v) != nil || v == "" {
						continue
					}
					var bubble struct {
						CreatedAt  any    `json:"createdAt"`
						ModelType  string `json:"modelType"`
						ModelInfo  *struct {
							ModelName string `json:"modelName"`
						} `json:"modelInfo"`
						TokenCount *struct {
							InputTokens  int64 `json:"inputTokens"`
							OutputTokens int64 `json:"outputTokens"`
						} `json:"tokenCount"`
					}
					if json.Unmarshal([]byte(v), &bubble) != nil || bubble.TokenCount == nil {
						continue
					}
					if bubble.TokenCount.InputTokens+bubble.TokenCount.OutputTokens <= 0 {
						continue
					}
					rawModel := bubble.ModelType
					if rawModel == "" && bubble.ModelInfo != nil {
						rawModel = bubble.ModelInfo.ModelName
					}
					if strings.TrimSpace(rawModel) == "" {
						rawModel = "cursor-default"
					}
					ts := parseFlexibleTime(bubble.CreatedAt)
					if ts == 0 {
						ts = st.ModTime().Unix()
					}
					dispModel, prov := model.NormalizeModelAndProvider(rawModel, "cursor")
					events = append(events, model.UsageEvent{
						EventID:             model.HashEventID("cursor", k),
						Timestamp:           ts,
						Harness:             "cursor",
						Provider:            prov,
						Model:               dispModel,
						RawModel:            rawModel,
						UncachedInputTokens: clampZero(bubble.TokenCount.InputTokens),
						OutputTokens:        clampZero(bubble.TokenCount.OutputTokens),
						RequestCount:        1,
					})
				}
				rows.Close()
			}
		}
		cleanup()
		cs.Set(key, collector.FileCursor{Size: size, ModTimeNS: modNS})
	}
	return events, nil, detected
}
