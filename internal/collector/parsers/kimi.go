package parsers

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"loom_trace/internal/collector"
	"loom_trace/internal/model"
)

type kimiWireLine struct {
	Timestamp any `json:"timestamp"`
	Message   *struct {
		Type    string          `json:"type"`
		Payload json.RawMessage `json:"payload"`
	} `json:"message"`
}

type kimiStatusPayload struct {
	MessageID  string `json:"message_id"`
	TokenUsage *struct {
		InputOther         int64 `json:"input_other"`
		Output             int64 `json:"output"`
		InputCacheRead     int64 `json:"input_cache_read"`
		InputCacheCreation int64 `json:"input_cache_creation"`
	} `json:"token_usage"`
}

type kimiToolPayload struct {
	Function struct {
		Name string `json:"name"`
	} `json:"function"`
}

var reTomlDefaultModel = regexp.MustCompile(`(?m)^\s*default_model\s*=\s*"([^"]+)"`)

// ParseKimiCode reads ~/.kimi/sessions/*/*/wire.jsonl and ~/.kimi-code/sessions/**/wire.jsonl.
// Verified schema: input_other is uncached; total_input = input_other + input_cache_read + input_cache_creation.
func ParseKimiCode(home string, cs *collector.CursorStore) ([]model.UsageEvent, []model.QuotaSnapshot, bool) {
	roots := []string{
		filepath.Join(home, ".kimi"),
		filepath.Join(home, ".kimi-code"),
	}
	if env := strings.TrimSpace(os.Getenv("KIMI_CODE_HOME")); env != "" {
		roots = append(roots, env)
	}

	detected := false
	var events []model.UsageEvent

	for _, root := range roots {
		sessRoot := filepath.Join(root, "sessions")
		if st, err := os.Stat(sessRoot); err != nil || !st.IsDir() {
			continue
		}
		detected = true

		defaultModel := readKimiDefaultModel(filepath.Join(root, "config.toml"))
		if defaultModel == "" {
			defaultModel = "kimi-for-coding"
		}

		_ = filepath.WalkDir(sessRoot, func(fpath string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() || d.Name() != "wire.jsonl" {
				return nil
			}
			st, err := d.Info()
			if err != nil {
				return nil
			}
			key := "kimi:" + fpath
			if cur, ok := cs.Get(key); ok && cur.Size == st.Size() && cur.ModTimeNS == st.ModTime().UnixNano() {
				return nil
			}

			evs := parseKimiWireFile(fpath, defaultModel, st.ModTime().Unix())
			events = append(events, evs...)
			cs.Set(key, collector.FileCursor{
				Size:      st.Size(),
				ModTimeNS: st.ModTime().UnixNano(),
			})
			return nil
		})
	}
	return events, nil, detected
}

func readKimiDefaultModel(cfgPath string) string {
	b, err := os.ReadFile(cfgPath)
	if err != nil {
		return ""
	}
	m := reTomlDefaultModel.FindSubmatch(b)
	if len(m) >= 2 {
		return strings.TrimSpace(string(m[1]))
	}
	return ""
}

func parseKimiWireFile(fpath, defaultModel string, fallbackTS int64) []model.UsageEvent {
	f, err := os.Open(fpath)
	if err != nil {
		return nil
	}
	defer f.Close()

	var events []model.UsageEvent
	seenMsg := make(map[string]bool)
	var pendingTools map[string]int64
	var pendingToolCount, pendingMCPCount int64

	reader := bufio.NewReaderSize(f, 256*1024)
	lineNo := 0
	for {
		lineBytes, err := reader.ReadBytes('\n')
		if len(lineBytes) > 0 {
			lineNo++
			var rec kimiWireLine
			if json.Unmarshal(lineBytes, &rec) == nil && rec.Message != nil {
				switch rec.Message.Type {
				case "ToolCall":
					var tp kimiToolPayload
					if json.Unmarshal(rec.Message.Payload, &tp) == nil && tp.Function.Name != "" {
						if pendingTools == nil {
							pendingTools = make(map[string]int64)
						}
						pendingToolCount++
						if isMCPToolName(tp.Function.Name) {
							pendingMCPCount++
							pendingTools["mcp:"+tp.Function.Name]++
						} else {
							pendingTools[tp.Function.Name]++
						}
					}
				case "StatusUpdate":
					var sp kimiStatusPayload
					if json.Unmarshal(rec.Message.Payload, &sp) == nil && sp.TokenUsage != nil {
						u := sp.TokenUsage
						if u.InputOther+u.Output+u.InputCacheRead+u.InputCacheCreation <= 0 {
							break
						}
						dedup := sp.MessageID
						if dedup == "" {
							dedup = fmt.Sprintf("%s:%d", fpath, lineNo)
						}
						if seenMsg[dedup] {
							break
						}
						seenMsg[dedup] = true

						ts := parseFlexibleTime(rec.Timestamp)
						if ts == 0 {
							ts = fallbackTS
						}
						dispModel, prov := model.NormalizeModelAndProvider(defaultModel, "moonshot")
						events = append(events, model.UsageEvent{
							EventID:             model.HashEventID("kimi-code", dedup),
							Timestamp:           ts,
							Harness:             "kimi-code",
							Provider:            prov,
							Model:               dispModel,
							RawModel:            defaultModel,
							UncachedInputTokens: clampZero(u.InputOther),
							CacheReadTokens:     clampZero(u.InputCacheRead),
							CacheWriteTokens:    clampZero(u.InputCacheCreation),
							OutputTokens:        clampZero(u.Output),
							RequestCount:        1,
							ToolCalls:           pendingToolCount,
							MCPCalls:            pendingMCPCount,
							MCPTools:            pendingTools,
						})
						pendingTools = nil
						pendingToolCount = 0
						pendingMCPCount = 0
					}
				}
			}
		}
		if err != nil {
			break
		}
	}
	return events
}
