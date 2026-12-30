package collector

import (
	"bytes"
	"context"
	"encoding/json"
	"math"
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

type agyUsageResponse struct {
	Status  string `json:"status"`
	Command *struct {
		Name string `json:"name"`
		Data *struct {
			Tier   string `json:"tier"`
			Plan   string `json:"plan"`
			Groups []struct {
				Name    string `json:"name"`
				Buckets []struct {
					ID                string  `json:"id"`
					Name              string  `json:"name"`
					Window            string  `json:"window"`
					RemainingFraction float64 `json:"remaining_fraction"`
					ResetTime         string  `json:"reset_time"`
				} `json:"buckets"`
			} `json:"groups"`
		} `json:"data"`
	} `json:"command"`
}

func probeAntigravityQuota(parent context.Context) []model.QuotaSnapshot {
	bin := findAgyBinary()
	if bin == "" {
		return nil
	}
	ctx, cancel := context.WithTimeout(parent, 20*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, bin, "usage", "--json")
	cmd.Stdin = nil
	hideConsoleWindow(cmd)
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	if err := cmd.Run(); err != nil {
		return nil
	}

	raw := bytes.TrimSpace(stdout.Bytes())
	if len(raw) == 0 {
		return nil
	}

	now := time.Now().Unix()

	// Primary exact schema: { status: "SUCCESS", command: { name: "usage", data: { groups: [...] } } }
	var parsed agyUsageResponse
	if err := json.Unmarshal(raw, &parsed); err == nil && parsed.Command != nil && parsed.Command.Data != nil && len(parsed.Command.Data.Groups) > 0 {
		planBadge := "官方实测"
		if parsed.Command.Data.Tier != "" {
			planBadge = parsed.Command.Data.Tier
		} else if parsed.Command.Data.Plan != "" {
			planBadge = parsed.Command.Data.Plan
		}

		var snapshots []model.QuotaSnapshot
		for _, g := range parsed.Command.Data.Groups {
			label := normalizeAgyGroupName(g.Name)
			snap := model.QuotaSnapshot{
				Provider:   "Google Antigravity",
				GroupLabel: label,
				PlanBadge:  planBadge,
				ShortLabel: "5小时",
				LongLabel:  "7天",
				Source:     "cli",
				UpdatedAt:  now,
			}
			for _, b := range g.Buckets {
				usedPct := clampPct(math.Round((1.0-b.RemainingFraction)*1000) / 10.0)
				resetTS := parseISOUnix(b.ResetTime)
				win := strings.ToLower(strings.TrimSpace(b.Window))
				switch {
				case win == "5h" || strings.Contains(win, "hour") || strings.Contains(strings.ToLower(b.ID), "5h"):
					snap.ShortUsedPct = usedPct
					snap.ShortResetAt = resetTS
					snap.ShortLabel = "5小时"
				case win == "weekly" || strings.Contains(win, "week") || strings.Contains(win, "7d") || strings.Contains(strings.ToLower(b.ID), "weekly"):
					snap.LongUsedPct = usedPct
					snap.LongResetAt = resetTS
					snap.LongLabel = "7天"
				}
			}
			snapshots = append(snapshots, snap)
		}
		if len(snapshots) > 0 {
			return snapshots
		}
	}

	return nil
}

func normalizeAgyGroupName(raw string) string {
	low := strings.ToLower(strings.TrimSpace(raw))
	switch {
	case strings.Contains(low, "gemini"):
		return "Gemini"
	case strings.Contains(low, "claude") && strings.Contains(low, "gpt"):
		return "Claude & GPT"
	case raw == "":
		return "默认池"
	default:
		return strings.TrimSpace(raw)
	}
}

func parseISOUnix(s string) int64 {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0
	}
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.Unix()
		}
	}
	return 0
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
