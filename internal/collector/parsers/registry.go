package parsers

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"loom_trace/internal/collector"
	"loom_trace/internal/model"
)

type ScanResult struct {
	Events    []model.UsageEvent
	Quotas    []model.QuotaSnapshot
	Harnesses []string
}

type ParserFunc func(home string, cs *collector.CursorStore) (events []model.UsageEvent, quotas []model.QuotaSnapshot, detected bool)

func ScanAll(cs *collector.CursorStore) ScanResult {
	home, _ := os.UserHomeDir()
	allParsers := []struct {
		name string
		fn   ParserFunc
	}{
		{"antigravity", ParseAntigravity},
		{"claude-code", ParseClaudeCode},
		{"opencode", ParseOpenCode},
		{"kimi-code", ParseKimiCode},
		{"openclaw", ParseOpenClaw},
		{"zcode", ParseZCode},
		{"codex", ParseCodex},
		{"qwen-code", ParseQwenAndGemini},
		{"cline", ParseClineFamily},
		{"cursor", ParseCursorIDE},
	}

	var res ScanResult
	seenHarness := make(map[string]bool)

	for _, p := range allParsers {
		evs, qs, detected := p.fn(home, cs)
		if detected {
			if !seenHarness[p.name] {
				seenHarness[p.name] = true
				res.Harnesses = append(res.Harnesses, p.name)
			}
		}
		for _, e := range evs {
			if e.Harness != "" && !seenHarness[e.Harness] {
				seenHarness[e.Harness] = true
				res.Harnesses = append(res.Harnesses, e.Harness)
			}
		}
		res.Events = append(res.Events, evs...)
		res.Quotas = append(res.Quotas, qs...)
	}
	return res
}

func parseFlexibleTime(v any) int64 {
	switch t := v.(type) {
	case string:
		s := strings.TrimSpace(t)
		if s == "" {
			return 0
		}
		for _, layout := range []string{
			time.RFC3339Nano,
			time.RFC3339,
			"2006-01-02T15:04:05.000Z",
			"2006-01-02 15:04:05",
		} {
			if parsed, err := time.Parse(layout, s); err == nil {
				return parsed.Unix()
			}
		}
	case float64:
		if t > 1e12 {
			return int64(t / 1000.0)
		}
		return int64(t)
	case int64:
		if t > 1e12 {
			return t / 1000
		}
		return t
	}
	return 0
}

func ideConfigRoots(home string) []string {
	var roots []string
	switch runtime.GOOS {
	case "windows":
		if app := os.Getenv("APPDATA"); app != "" {
			roots = append(roots, app)
		}
		roots = append(roots, filepath.Join(home, "AppData", "Roaming"))
	case "darwin":
		roots = append(roots, filepath.Join(home, "Library", "Application Support"))
	default:
		if xdg := os.Getenv("XDG_CONFIG_HOME"); xdg != "" {
			roots = append(roots, xdg)
		}
		roots = append(roots, filepath.Join(home, ".config"))
	}
	// Deduplicate
	seen := make(map[string]bool)
	out := make([]string, 0, len(roots))
	for _, r := range roots {
		clean := filepath.Clean(r)
		if !seen[clean] {
			seen[clean] = true
			out = append(out, clean)
		}
	}
	return out
}

func clampZero(v int64) int64 {
	if v < 0 {
		return 0
	}
	return v
}

func isMCPToolName(name string) bool {
	low := strings.ToLower(strings.TrimSpace(name))
	return low == "call_mcp_tool" ||
		low == "read_resource" ||
		low == "list_resources" ||
		low == "use_mcp_tool" ||
		low == "access_mcp_resource" ||
		strings.HasPrefix(low, "mcp__") ||
		strings.HasPrefix(low, "mcp_") ||
		strings.HasPrefix(low, "mcp:")
}
