package model

import (
	"regexp"
	"strings"
)

var (
	reTrailingDate6 = regexp.MustCompile(`-(20\d{6}|\d{6})$`)
	reTrailingDate8 = regexp.MustCompile(`-20\d{2}-?\d{2}-?\d{2}$`)
	reVersionDash   = regexp.MustCompile(`(?i)^(glm|deepseek-v|gpt|claude-[a-z]+|gemini|qwen|kimi-k)-?(\d+)-(\d+)(.*)$`)
)

// HarnessDisplayName returns a clean human-readable label for known harness IDs.
func HarnessDisplayName(h string) string {
	switch strings.ToLower(strings.TrimSpace(h)) {
	case "antigravity":
		return "Google Antigravity"
	case "claude-code":
		return "Claude Code"
	case "codex":
		return "OpenAI Codex"
	case "opencode":
		return "OpenCode"
	case "kimi-code":
		return "Kimi Code"
	case "openclaw":
		return "OpenClaw"
	case "zcode":
		return "智谱 ZCode"
	case "qwen-code":
		return "Qwen Code"
	case "gemini-cli":
		return "Gemini CLI"
	case "cline":
		return "Cline"
	case "roo-code":
		return "Roo Code"
	case "kilo-code":
		return "Kilo Code"
	case "cursor":
		return "Cursor"
	case "trae":
		return "Trae"
	case "codebuddy":
		return "CodeBuddy"
	default:
		if h == "" {
			return "Unknown"
		}
		return h
	}
}

// NormalizeModelAndProvider cleans dated suffixes and standardizes casing/provider attribution
// so charts don't fragment identical models by minor build timestamps while preserving distinct variants.
func NormalizeModelAndProvider(rawModel, hintProvider string) (displayModel string, provider string) {
	raw := strings.TrimSpace(rawModel)
	if raw == "" {
		raw = "unknown"
	}

	// Strip vendor path prefixes like "anthropic/claude-..." or "openrouter/..."
	hint := strings.ToLower(strings.TrimSpace(hintProvider))
	if idx := strings.LastIndex(raw, "/"); idx >= 0 && idx < len(raw)-1 {
		prefix := strings.ToLower(raw[:idx])
		if hint == "" || hint == "openrouter" || hint == "cline" {
			hint = prefix
		}
		raw = raw[idx+1:]
	}

	// Strip :free / :thinking tags if needed while keeping meaningful suffix
	clean := strings.TrimSpace(raw)
	clean = reTrailingDate8.ReplaceAllString(clean, "")
	clean = reTrailingDate6.ReplaceAllString(clean, "")

	low := strings.ToLower(clean)

	// Infer provider from model family if missing or generic
	switch {
	case strings.Contains(low, "glm"):
		provider = "zhipu"
	case strings.Contains(low, "deepseek"):
		provider = "deepseek"
	case strings.Contains(low, "claude"):
		provider = "anthropic"
	case strings.Contains(low, "gemini"):
		provider = "google"
	case strings.Contains(low, "gpt") || strings.HasPrefix(low, "o1") || strings.HasPrefix(low, "o3") || strings.HasPrefix(low, "o4") || strings.Contains(low, "codex"):
		provider = "openai"
	case strings.Contains(low, "kimi") || strings.Contains(low, "moonshot"):
		provider = "moonshot"
	case strings.Contains(low, "qwen") || strings.Contains(low, "qwq"):
		provider = "alibaba"
	case strings.Contains(low, "doubao") || strings.Contains(low, "seed"):
		provider = "bytedance"
	case strings.Contains(low, "minimax"):
		provider = "minimax"
	case strings.Contains(low, "grok"):
		provider = "xai"
	case strings.Contains(low, "kat-coder") || strings.Contains(low, "kwai"):
		provider = "kuaishou"
	default:
		if hint != "" {
			provider = hint
		} else {
			provider = "other"
		}
	}

	// Standardize dotted version formatting for popular families
	displayModel = formatModelDisplay(clean)
	return displayModel, provider
}

func formatModelDisplay(m string) string {
	low := strings.ToLower(m)

	// GLM family: glm-5-3-flash -> GLM-5.3-Flash, glm-4-7 -> GLM-4.7
	if strings.HasPrefix(low, "glm-") {
		rest := m[4:]
		parts := strings.Split(rest, "-")
		if len(parts) >= 2 && isDigits(parts[0]) && isDigits(parts[1]) {
			ver := parts[0] + "." + parts[1]
			tail := parts[2:]
			return joinTitle("GLM-"+ver, tail)
		}
		return joinTitle("GLM", parts)
	}

	// DeepSeek family: deepseek-v4-1-flash -> DeepSeek-V4.1-Flash
	if strings.HasPrefix(low, "deepseek-") {
		rest := m[9:]
		parts := strings.Split(rest, "-")
		if len(parts) >= 2 && strings.HasPrefix(strings.ToLower(parts[0]), "v") && isDigits(parts[0][1:]) && isDigits(parts[1]) {
			ver := "V" + parts[0][1:] + "." + parts[1]
			return joinTitle("DeepSeek-"+ver, parts[2:])
		}
		return joinTitle("DeepSeek", parts)
	}

	// Claude family: claude-opus-4-6 -> Claude-Opus-4.6, claude-3-7-sonnet -> Claude-3.7-Sonnet
	if strings.HasPrefix(low, "claude-") {
		parts := strings.Split(m[7:], "-")
		out := []string{"Claude"}
		for i := 0; i < len(parts); i++ {
			if i+1 < len(parts) && isDigits(parts[i]) && isDigits(parts[i+1]) {
				out = append(out, parts[i]+"."+parts[i+1])
				i++
			} else {
				out = append(out, titleToken(parts[i]))
			}
		}
		return strings.Join(out, "-")
	}

	// Gemini family: gemini-4-neon-medium -> Gemini-4-Neon-Medium, gemini-2-5-pro -> Gemini-2.5-Pro
	if strings.HasPrefix(low, "gemini-") {
		parts := strings.Split(m[7:], "-")
		out := []string{"Gemini"}
		for i := 0; i < len(parts); i++ {
			if i+1 < len(parts) && isDigits(parts[i]) && isDigits(parts[i+1]) {
				out = append(out, parts[i]+"."+parts[i+1])
				i++
			} else {
				out = append(out, titleToken(parts[i]))
			}
		}
		return strings.Join(out, "-")
	}

	// GPT family: gpt-5-nano -> GPT-5-Nano, gpt-5-4-codex -> GPT-5.4-Codex
	if strings.HasPrefix(low, "gpt-") {
		parts := strings.Split(m[4:], "-")
		out := []string{"GPT"}
		for i := 0; i < len(parts); i++ {
			if i+1 < len(parts) && isDigits(parts[i]) && isDigits(parts[i+1]) {
				out = append(out, parts[i]+"."+parts[i+1])
				i++
			} else {
				out = append(out, titleToken(parts[i]))
			}
		}
		return strings.Join(out, "-")
	}

	// Kimi family: kimi-k2.5 / kimi-for-coding
	if strings.HasPrefix(low, "kimi-") {
		parts := strings.Split(m[5:], "-")
		return joinTitle("Kimi", parts)
	}

	// Qwen family
	if strings.HasPrefix(low, "qwen") {
		parts := strings.Split(m, "-")
		parts[0] = "Qwen" + parts[0][4:]
		for i := 1; i < len(parts); i++ {
			parts[i] = titleToken(parts[i])
		}
		return strings.Join(parts, "-")
	}

	// Generic title-case hyphenated tokens if all lowercase
	if m == low {
		parts := strings.Split(m, "-")
		for i := range parts {
			parts[i] = titleToken(parts[i])
		}
		return strings.Join(parts, "-")
	}
	return m
}

func joinTitle(prefix string, parts []string) string {
	out := []string{prefix}
	for _, p := range parts {
		if p != "" {
			out = append(out, titleToken(p))
		}
	}
	return strings.Join(out, "-")
}

func titleToken(s string) string {
	if s == "" {
		return ""
	}
	low := strings.ToLower(s)
	switch low {
	case "gpt", "glm", "ai", "mcp", "cli", "vl", "r1", "v3", "v4":
		return strings.ToUpper(low)
	case "k2", "k2.5":
		return strings.ToUpper(low)
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

type modelPrice struct {
	inputPerM      float64
	cacheReadPerM  float64
	cacheWritePerM float64
	outputPerM     float64
}

// EstimateCostUSD estimates API-equivalent USD cost based on standard published per-1M rates.
func EstimateCostUSD(model string, uncachedIn, cacheRead, cacheWrite, out, reasoning int64) float64 {
	low := strings.ToLower(model)
	p := modelPrice{inputPerM: 1.5, cacheReadPerM: 0.15, cacheWritePerM: 1.875, outputPerM: 6.0}

	switch {
	case strings.Contains(low, "claude-opus"):
		p = modelPrice{15.0, 1.5, 18.75, 75.0}
	case strings.Contains(low, "claude-sonnet"):
		p = modelPrice{3.0, 0.3, 3.75, 15.0}
	case strings.Contains(low, "claude-haiku"):
		p = modelPrice{0.8, 0.08, 1.0, 4.0}
	case strings.Contains(low, "gemini") && strings.Contains(low, "flash"):
		p = modelPrice{0.15, 0.0375, 0.15, 0.60}
	case strings.Contains(low, "gemini"):
		p = modelPrice{1.25, 0.3125, 1.25, 10.0}
	case strings.Contains(low, "gpt-5-nano") || strings.Contains(low, "mini"):
		p = modelPrice{0.25, 0.025, 0.25, 2.0}
	case strings.Contains(low, "gpt-5") || strings.Contains(low, "gpt-4") || strings.Contains(low, "codex"):
		p = modelPrice{2.5, 0.25, 2.5, 10.0}
	case strings.Contains(low, "glm") && (strings.Contains(low, "flash") || strings.Contains(low, "air")):
		p = modelPrice{0.10, 0.02, 0.10, 0.40}
	case strings.Contains(low, "glm"):
		p = modelPrice{0.60, 0.12, 0.60, 2.20}
	case strings.Contains(low, "deepseek") && strings.Contains(low, "flash"):
		p = modelPrice{0.14, 0.028, 0.14, 0.42}
	case strings.Contains(low, "deepseek"):
		p = modelPrice{0.28, 0.028, 0.28, 0.84}
	case strings.Contains(low, "kimi"):
		p = modelPrice{0.60, 0.15, 0.60, 2.50}
	case strings.Contains(low, "qwen"):
		p = modelPrice{0.40, 0.08, 0.40, 1.60}
	case strings.Contains(low, "doubao") || strings.Contains(low, "seed"):
		p = modelPrice{0.30, 0.06, 0.30, 1.20}
	}

	totalOut := float64(out + reasoning)
	cost := (float64(uncachedIn)*p.inputPerM +
		float64(cacheRead)*p.cacheReadPerM +
		float64(cacheWrite)*p.cacheWritePerM +
		totalOut*p.outputPerM) / 1_000_000.0
	if cost < 0 {
		return 0
	}
	return cost
}
