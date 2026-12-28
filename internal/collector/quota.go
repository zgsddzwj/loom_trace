package collector

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"loom_trace/internal/model"
)

// CollectQuotas attempts non-blocking local CLI quota probes (e.g. `agy usage --json`).
// Always bounded by a strict timeout so slow/offline CLI tools never delay token syncing.
func CollectQuotas(ctx context.Context) []model.QuotaSnapshot {
	var out []model.QuotaSnapshot

	if agyQuotas := probeAntigravityQuota(ctx); len(agyQuotas) > 0 {
		out = append(out, agyQuotas...)
	}
	return out
}

func findAgyBinary() string {
	if p, err := exec.LookPath("agy"); err == nil {
		return p
	}
	home, _ := os.UserHomeDir()
	var candidates []string
	if runtime.GOOS == "windows" {
		localApp := os.Getenv("LOCALAPPDATA")
		if localApp != "" {
			candidates = append(candidates, filepath.Join(localApp, "agy", "bin", "agy.exe"))
		}
		candidates = append(candidates, filepath.Join(home, "AppData", "Local", "agy", "bin", "agy.exe"))
	} else {
		candidates = append(candidates,
			filepath.Join(home, ".local", "bin", "agy"),
			"/usr/local/bin/agy",
			filepath.Join(home, ".gemini", "antigravity", "bin", "agy"),
		)
	}
	for _, c := range candidates {
		if st, err := os.Stat(c); err == nil && !st.IsDir() {
			return c
		}
	}
	return ""
}

func probeAntigravityQuota(parent context.Context) []model.QuotaSnapshot {
	bin := findAgyBinary()
	if bin == "" {
		return nil
	}
	ctx, cancel := context.WithTimeout(parent, 15*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, bin, "usage", "--json")
	cmd.Stdin = nil
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	if err := cmd.Run(); err != nil {
		return nil
	}

	raw := bytes.TrimSpace(stdout.Bytes())
	if len(raw) == 0 {
		return nil
	}

	// Parse flexibly across Antigravity CLI JSON schemas
	var obj map[string]any
	if err := json.Unmarshal(raw, &obj); err != nil {
		return nil
	}
	now := time.Now().Unix()
	planBadge := "AI Plan"
	if tier, ok := obj["tier"].(string); ok && tier != "" {
		planBadge = tier
	} else if plan, ok := obj["plan"].(string); ok && plan != "" {
		planBadge = plan
	}

	var snapshots []model.QuotaSnapshot
	extractBuckets := func(arr []any) {
		for _, item := range arr {
			m, ok := item.(map[string]any)
			if !ok {
				continue
			}
			group, _ := m["group"].(string)
			if group == "" {
				group, _ = m["name"].(string)
			}
			if group == "" {
				group, _ = m["model_group"].(string)
			}
			if group == "" {
				group = "Gemini"
			}
			shortPct := extractPct(m, "five_hour_used_pct", "session_used_pct", "short_used_pct", "used_pct")
			longPct := extractPct(m, "weekly_used_pct", "seven_day_used_pct", "long_used_pct")
			if rem, ok := getFloat(m, "remaining_pct", "remainingPercent"); ok && shortPct == 0 {
				shortPct = clampPct(100 - rem)
			}
			snapshots = append(snapshots, model.QuotaSnapshot{
				Provider:     "Google Antigravity",
				GroupLabel:   group,
				PlanBadge:    planBadge,
				ShortLabel:   "5小时",
				ShortUsedPct: clampPct(shortPct),
				LongLabel:    "7天",
				LongUsedPct:  clampPct(longPct),
				Source:       "cli",
				UpdatedAt:    now,
			})
		}
	}

	for _, key := range []string{"pools", "quotas", "buckets", "groups", "limits"} {
		if arr, ok := obj[key].([]any); ok {
			extractBuckets(arr)
		}
	}
	return snapshots
}

func extractPct(m map[string]any, keys ...string) float64 {
	if v, ok := getFloat(m, keys...); ok {
		if v > 0 && v <= 1.0 && !strings.Contains(strings.Join(keys, ","), "100") {
			// normalize 0..1 ratios only if clearly fractional? Keep safe: most CLI output 0..100
			return v * 100
		}
		return v
	}
	return 0
}

func getFloat(m map[string]any, keys ...string) (float64, bool) {
	for _, k := range keys {
		if v, ok := m[k]; ok {
			switch t := v.(type) {
			case float64:
				return t, true
			case int64:
				return float64(t), true
			}
		}
	}
	return 0, false
}

func clampPct(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 100 {
		return 100
	}
	return v
}
