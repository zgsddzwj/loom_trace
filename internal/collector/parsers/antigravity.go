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

type agTranscriptLine struct {
	StepIndex       int    `json:"step_index"`
	Source          string `json:"source"`
	Type            string `json:"type"`
	CreatedAt       string `json:"created_at"`
	Model           string `json:"model"`
	InputTokens     int64  `json:"input_tokens"`
	CacheReadTokens int64  `json:"cache_read_tokens"`
	OutputTokens    int64  `json:"output_tokens"`
	ToolCalls       []struct {
		Name string         `json:"name"`
		Args map[string]any `json:"args"`
	} `json:"tool_calls"`
}

// ParseAntigravity reads ~/.gemini/antigravity/brain/*/.system_generated/logs/transcript.jsonl.
// Verified schema: input_tokens is uncached input; total_input = input_tokens + cache_read_tokens.
func ParseAntigravity(home string, cs *collector.CursorStore) ([]model.UsageEvent, []model.QuotaSnapshot, bool) {
	roots := []string{
		filepath.Join(home, ".gemini", "antigravity", "brain"),
	}
	if env := strings.TrimSpace(os.Getenv("ANTIGRAVITY_DATA_DIR")); env != "" {
		roots = append(roots, filepath.Join(env, "brain"))
	}

	detected := false
	var events []model.UsageEvent

	for _, root := range roots {
		if st, err := os.Stat(root); err != nil || !st.IsDir() {
			continue
		}
		detected = true
		pattern := filepath.Join(root, "*", ".system_generated", "logs", "transcript.jsonl")
		files, _ := filepath.Glob(pattern)
		for _, fpath := range files {
			st, err := os.Stat(fpath)
			if err != nil {
				continue
			}
			key := "ag:" + fpath
			cur, hasCur := cs.Get(key)
			if hasCur && cur.Size == st.Size() && cur.ModTimeNS == st.ModTime().UnixNano() {
				continue
			}

			// Extract conversation ID from path: .../brain/<conv-id>/.system_generated/logs/transcript.jsonl
			convID := filepath.Base(filepath.Dir(filepath.Dir(filepath.Dir(fpath))))

			f, err := os.Open(fpath)
			if err != nil {
				continue
			}
			var offset int64
			if hasCur && cur.ByteOffset > 0 && cur.ByteOffset <= st.Size() {
				if _, err := f.Seek(cur.ByteOffset, 0); err == nil {
					offset = cur.ByteOffset
				}
			}

			reader := bufio.NewReaderSize(f, 256*1024)
			lineIdx := 0
			for {
				lineBytes, err := reader.ReadBytes('\n')
				if len(lineBytes) > 0 {
					if err == nil || lineBytes[len(lineBytes)-1] == '\n' {
						offset += int64(len(lineBytes))
					} else {
						// Incomplete line at EOF; don't advance past it
						break
					}
					lineIdx++
					var rec agTranscriptLine
					if json.Unmarshal(lineBytes, &rec) == nil {
						if rec.InputTokens > 0 || rec.OutputTokens > 0 || rec.CacheReadTokens > 0 {
							ts := parseFlexibleTime(rec.CreatedAt)
							if ts == 0 {
								ts = st.ModTime().Unix()
							}
							var toolCount, mcpCount int64
							mcpTools := make(map[string]int64)
							for _, tc := range rec.ToolCalls {
								if tc.Name == "" {
									continue
								}
								toolCount++
								if isMCPToolName(tc.Name) {
									mcpCount++
									tName := tc.Name
									if tc.Name == "call_mcp_tool" && tc.Args != nil {
										srv, _ := tc.Args["ServerName"].(string)
										tn, _ := tc.Args["ToolName"].(string)
										if srv != "" && tn != "" {
											tName = srv + "/" + tn
										}
									}
									mcpTools["mcp:"+tName]++
								} else {
									mcpTools[tc.Name]++
								}
							}
							evID := model.HashEventID("antigravity", convID, fmt.Sprintf("%d", rec.StepIndex), rec.CreatedAt, fmt.Sprintf("%d:%d:%d", rec.InputTokens, rec.CacheReadTokens, rec.OutputTokens))
							dispModel, prov := model.NormalizeModelAndProvider(rec.Model, "google")
							events = append(events, model.UsageEvent{
								EventID:             evID,
								Timestamp:           ts,
								Harness:             "antigravity",
								Provider:            prov,
								Model:               dispModel,
								RawModel:            rec.Model,
								UncachedInputTokens: clampZero(rec.InputTokens),
								CacheReadTokens:     clampZero(rec.CacheReadTokens),
								OutputTokens:        clampZero(rec.OutputTokens),
								RequestCount:        1,
								ToolCalls:           toolCount,
								MCPCalls:            mcpCount,
								MCPTools:            mcpTools,
							})
						}
					}
				}
				if err != nil {
					break
				}
			}
			_ = f.Close()
			cs.Set(key, collector.FileCursor{
				Size:       st.Size(),
				ModTimeNS:  st.ModTime().UnixNano(),
				ByteOffset: offset,
			})
		}
	}
	return events, nil, detected
}
