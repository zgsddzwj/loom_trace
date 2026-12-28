package parsers

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"loom_trace/internal/collector"
	"loom_trace/internal/model"
)

type claudeLine struct {
	UUID      string `json:"uuid"`
	Timestamp string `json:"timestamp"`
	Type      string `json:"type"`
	Message   *struct {
		ID      string          `json:"id"`
		Role    string          `json:"role"`
		Model   string          `json:"model"`
		Content json.RawMessage `json:"content"`
		Usage   *struct {
			InputTokens              int64 `json:"input_tokens"`
			CacheCreationInputTokens int64 `json:"cache_creation_input_tokens"`
			CacheReadInputTokens     int64 `json:"cache_read_input_tokens"`
			OutputTokens             int64 `json:"output_tokens"`
		} `json:"usage"`
	} `json:"message"`
}

// ParseClaudeCode reads ~/.claude/projects/**/*.jsonl and ~/.config/claude/projects/**/*.jsonl.
// Deduplicates multi-line streaming assistant blocks by message.id (keeping max token counts).
// Verified schema: input_tokens is uncached; total_input = input_tokens + cache_read + cache_creation.
func ParseClaudeCode(home string, cs *collector.CursorStore) ([]model.UsageEvent, []model.QuotaSnapshot, bool) {
	roots := []string{
		filepath.Join(home, ".claude", "projects"),
		filepath.Join(home, ".config", "claude", "projects"),
	}
	if env := strings.TrimSpace(os.Getenv("CLAUDE_CONFIG_DIR")); env != "" {
		roots = append(roots, filepath.Join(env, "projects"))
	}

	detected := false
	var events []model.UsageEvent

	for _, root := range roots {
		if st, err := os.Stat(root); err != nil || !st.IsDir() {
			continue
		}
		detected = true
		_ = filepath.WalkDir(root, func(fpath string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(strings.ToLower(d.Name()), ".jsonl") {
				return nil
			}
			st, err := d.Info()
			if err != nil {
				return nil
			}
			key := "claude:" + fpath
			if cur, ok := cs.Get(key); ok && cur.Size == st.Size() && cur.ModTimeNS == st.ModTime().UnixNano() {
				return nil
			}

			fileEvents := parseClaudeFile(fpath, st.ModTime().Unix())
			events = append(events, fileEvents...)
			cs.Set(key, collector.FileCursor{
				Size:      st.Size(),
				ModTimeNS: st.ModTime().UnixNano(),
			})
			return nil
		})
	}
	return events, nil, detected
}

func parseClaudeFile(fpath string, fallbackTS int64) []model.UsageEvent {
	f, err := os.Open(fpath)
	if err != nil {
		return nil
	}
	defer f.Close()

	// Deduplicate streaming assistant turns by message.id (fallback to uuid)
	byMsg := make(map[string]model.UsageEvent)
	order := make([]string, 0)

	reader := bufio.NewReaderSize(f, 256*1024)
	lineNo := 0
	for {
		lineBytes, err := reader.ReadBytes('\n')
		if len(lineBytes) > 0 {
			lineNo++
			var rec claudeLine
			if json.Unmarshal(lineBytes, &rec) == nil && rec.Message != nil && rec.Message.Usage != nil {
				u := rec.Message.Usage
				if u.InputTokens == 0 && u.OutputTokens == 0 && u.CacheReadInputTokens == 0 && u.CacheCreationInputTokens == 0 {
					if err != nil {
						break
					}
					continue
				}
				dedupKey := rec.Message.ID
				if dedupKey == "" {
					dedupKey = rec.UUID
				}
				if dedupKey == "" {
					dedupKey = fmt.Sprintf("%s:%d", fpath, lineNo)
				}

				ts := parseFlexibleTime(rec.Timestamp)
				if ts == 0 {
					ts = fallbackTS
				}
				dispModel, prov := model.NormalizeModelAndProvider(rec.Message.Model, "anthropic")

				var toolCalls, mcpCalls int64
				toolMap := make(map[string]int64)
				if len(rec.Message.Content) > 0 && rec.Message.Content[0] == '[' {
					var blocks []struct {
						Type string `json:"type"`
						Name string `json:"name"`
					}
					if json.Unmarshal(rec.Message.Content, &blocks) == nil {
						for _, b := range blocks {
							if b.Type == "tool_use" && b.Name != "" {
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

				ev := model.UsageEvent{
					EventID:             model.HashEventID("claude-code", dedupKey),
					Timestamp:           ts,
					Harness:             "claude-code",
					Provider:            prov,
					Model:               dispModel,
					RawModel:            rec.Message.Model,
					UncachedInputTokens: clampZero(u.InputTokens),
					CacheReadTokens:     clampZero(u.CacheReadInputTokens),
					CacheWriteTokens:    clampZero(u.CacheCreationInputTokens),
					OutputTokens:        clampZero(u.OutputTokens),
					RequestCount:        1,
					ToolCalls:           toolCalls,
					MCPCalls:            mcpCalls,
					MCPTools:            toolMap,
				}

				if existing, ok := byMsg[dedupKey]; ok {
					// Keep max tokens across streaming chunks and merge tools
					if ev.OutputTokens > existing.OutputTokens {
						existing.OutputTokens = ev.OutputTokens
					}
					if ev.UncachedInputTokens > existing.UncachedInputTokens {
						existing.UncachedInputTokens = ev.UncachedInputTokens
					}
					if ev.CacheReadTokens > existing.CacheReadTokens {
						existing.CacheReadTokens = ev.CacheReadTokens
					}
					if ev.CacheWriteTokens > existing.CacheWriteTokens {
						existing.CacheWriteTokens = ev.CacheWriteTokens
					}
					existing.ToolCalls += ev.ToolCalls
					existing.MCPCalls += ev.MCPCalls
					for k, v := range ev.MCPTools {
						if existing.MCPTools == nil {
							existing.MCPTools = make(map[string]int64)
						}
						existing.MCPTools[k] += v
					}
					byMsg[dedupKey] = existing
				} else {
					order = append(order, dedupKey)
					byMsg[dedupKey] = ev
				}
			}
		}
		if err != nil {
			break
		}
	}

	out := make([]model.UsageEvent, 0, len(order))
	for _, k := range order {
		out = append(out, byMsg[k])
	}
	return out
}
