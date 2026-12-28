package parsers

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"loom_trace/internal/collector"
	"loom_trace/internal/model"
)

type clineUIItem struct {
	TS        int64  `json:"ts"`
	Type      string `json:"type"`
	Say       string `json:"say"`
	Text      string `json:"text"`
	ModelInfo *struct {
		ProviderID string `json:"providerId"`
		ModelID    string `json:"modelId"`
	} `json:"modelInfo"`
}

type clineAPIReqPayload struct {
	TokensIn    int64   `json:"tokensIn"`
	TokensOut   int64   `json:"tokensOut"`
	CacheReads  int64   `json:"cacheReads"`
	CacheWrites int64   `json:"cacheWrites"`
	Cost        float64 `json:"cost"`
}

// ParseClineFamily scans Cline, Roo Code, and Kilo Code task logs across VS Code, Cursor,
// Trae, Trae CN, Windsurf, Qoder, CodeBuddy, and CodeBuddy CN.
func ParseClineFamily(home string, cs *collector.CursorStore) ([]model.UsageEvent, []model.QuotaSnapshot, bool) {
	ideNames := []string{"Code", "Cursor", "Trae", "Trae CN", "Windsurf", "Qoder", "CodeBuddy", "CodeBuddy CN"}
	extensions := []struct {
		extID   string
		harness string
	}{
		{"saoudrizwan.claude-dev", "cline"},
		{"rooveterinaryinc.roo-cline", "roo-code"},
		{"kilocode.kilo-code", "kilo-code"},
	}

	var events []model.UsageEvent
	detected := false

	for _, root := range ideConfigRoots(home) {
		for _, ide := range ideNames {
			gsDir := filepath.Join(root, ide, "User", "globalStorage")
			if st, err := os.Stat(gsDir); err != nil || !st.IsDir() {
				continue
			}
			for _, ext := range extensions {
				tasksDir := filepath.Join(gsDir, ext.extID, "tasks")
				if st, err := os.Stat(tasksDir); err != nil || !st.IsDir() {
					continue
				}
				detected = true
				files, _ := filepath.Glob(filepath.Join(tasksDir, "*", "ui_messages.json"))
				for _, fpath := range files {
					fst, err := os.Stat(fpath)
					if err != nil {
						continue
					}
					key := ext.harness + ":" + fpath
					if cur, ok := cs.Get(key); ok && cur.Size == fst.Size() && cur.ModTimeNS == fst.ModTime().UnixNano() {
						continue
					}
					events = append(events, parseClineTaskFile(fpath, ext.harness)...)
					cs.Set(key, collector.FileCursor{Size: fst.Size(), ModTimeNS: fst.ModTime().UnixNano()})
				}
			}
		}
	}
	return events, nil, detected
}

func parseClineTaskFile(fpath, harness string) []model.UsageEvent {
	b, err := os.ReadFile(fpath)
	if err != nil {
		return nil
	}
	var items []clineUIItem
	if json.Unmarshal(b, &items) != nil {
		return nil
	}
	taskID := filepath.Base(filepath.Dir(fpath))
	var events []model.UsageEvent
	var pendingMCP int64
	var pendingTools map[string]int64

	for idx, it := range items {
		if it.Say == "mcp_server_request_started" || it.Say == "use_mcp_server" {
			pendingMCP++
			if pendingTools == nil {
				pendingTools = make(map[string]int64)
			}
			var mcpObj struct {
				ServerName string `json:"serverName"`
				ToolName   string `json:"toolName"`
			}
			tName := "mcp_server"
			if json.Unmarshal([]byte(it.Text), &mcpObj) == nil && mcpObj.ToolName != "" {
				if mcpObj.ServerName != "" {
					tName = mcpObj.ServerName + "/" + mcpObj.ToolName
				} else {
					tName = mcpObj.ToolName
				}
			}
			pendingTools["mcp:"+tName]++
			continue
		}
		if it.Say != "api_req_started" || it.Text == "" {
			continue
		}
		var pay clineAPIReqPayload
		if json.Unmarshal([]byte(it.Text), &pay) != nil {
			continue
		}
		if pay.TokensIn+pay.TokensOut+pay.CacheReads+pay.CacheWrites <= 0 {
			continue
		}
		rawModel := "unknown"
		hintProv := harness
		if it.ModelInfo != nil {
			if it.ModelInfo.ModelID != "" {
				rawModel = it.ModelInfo.ModelID
			}
			if it.ModelInfo.ProviderID != "" {
				hintProv = it.ModelInfo.ProviderID
			}
		}
		dispModel, prov := model.NormalizeModelAndProvider(rawModel, hintProv)
		ts := parseFlexibleTime(it.TS)

		// Safe heuristic: Anthropic reports uncached tokensIn separately; OpenAI/OpenRouter include cacheReads in tokensIn
		uncachedIn := pay.TokensIn
		if pay.CacheReads > 0 && pay.TokensIn >= pay.CacheReads && !strings.Contains(strings.ToLower(hintProv), "anthropic") {
			uncachedIn = pay.TokensIn - pay.CacheReads
		}

		events = append(events, model.UsageEvent{
			EventID:             model.HashEventID(harness, taskID, fmt.Sprintf("%d:%d", idx, it.TS)),
			Timestamp:           ts,
			Harness:             harness,
			Provider:            prov,
			Model:               dispModel,
			RawModel:            rawModel,
			UncachedInputTokens: clampZero(uncachedIn),
			CacheReadTokens:     clampZero(pay.CacheReads),
			CacheWriteTokens:    clampZero(pay.CacheWrites),
			OutputTokens:        clampZero(pay.TokensOut),
			RequestCount:        1,
			ToolCalls:           pendingMCP,
			MCPCalls:            pendingMCP,
			MCPTools:            pendingTools,
			CostUSD:             pay.Cost,
		})
		pendingMCP = 0
		pendingTools = nil
	}
	return events
}
