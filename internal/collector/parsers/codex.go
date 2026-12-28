package parsers

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"loom_trace/internal/collector"
	"loom_trace/internal/model"
)

type codexUsageBlock struct {
	InputTokens           int64 `json:"input_tokens"`
	CachedInputTokens     int64 `json:"cached_input_tokens"`
	OutputTokens          int64 `json:"output_tokens"`
	ReasoningOutputTokens int64 `json:"reasoning_output_tokens"`
	TotalTokens           int64 `json:"total_tokens"`
}

type codexRateWindow struct {
	UsedPercent   float64 `json:"used_percent"`
	WindowMinutes int     `json:"window_minutes"`
	ResetsAt      int64   `json:"resets_at"`
}

// ParseCodex reads ~/.codex/sessions/**/*.jsonl and ~/.codex/archived_sessions/**/*.jsonl.
// Handles cumulative total_token_usage -> delta conversion cleanly and extracts rate_limits quota snapshots.
func ParseCodex(home string, cs *collector.CursorStore) ([]model.UsageEvent, []model.QuotaSnapshot, bool) {
	codexHome := strings.TrimSpace(os.Getenv("CODEX_HOME"))
	if codexHome == "" {
		codexHome = filepath.Join(home, ".codex")
	}
	if st, err := os.Stat(codexHome); err != nil || !st.IsDir() {
		return nil, nil, false
	}

	roots := []string{
		filepath.Join(codexHome, "sessions"),
		filepath.Join(codexHome, "archived_sessions"),
	}

	var events []model.UsageEvent
	var latestQuota *model.QuotaSnapshot
	var latestQuotaTS int64

	for _, root := range roots {
		if st, err := os.Stat(root); err != nil || !st.IsDir() {
			continue
		}
		_ = filepath.WalkDir(root, func(fpath string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(strings.ToLower(d.Name()), ".jsonl") {
				return nil
			}
			st, err := d.Info()
			if err != nil {
				return nil
			}
			key := "codex:" + fpath
			if cur, ok := cs.Get(key); ok && cur.Size == st.Size() && cur.ModTimeNS == st.ModTime().UnixNano() {
				return nil
			}

			evs, q, qts := parseCodexFile(fpath, st.ModTime().Unix())
			events = append(events, evs...)
			if q != nil && qts > latestQuotaTS {
				latestQuotaTS = qts
				latestQuota = q
			}
			cs.Set(key, collector.FileCursor{
				Size:      st.Size(),
				ModTimeNS: st.ModTime().UnixNano(),
			})
			return nil
		})
	}

	var quotas []model.QuotaSnapshot
	if latestQuota != nil && time.Now().Unix()-latestQuota.UpdatedAt < 86400 {
		quotas = append(quotas, *latestQuota)
	}
	return events, quotas, true
}

func parseCodexFile(fpath string, fallbackTS int64) ([]model.UsageEvent, *model.QuotaSnapshot, int64) {
	f, err := os.Open(fpath)
	if err != nil {
		return nil, nil, 0
	}
	defer f.Close()

	var events []model.UsageEvent
	var latestQuota *model.QuotaSnapshot
	var latestQuotaTS int64

	curModel := "gpt-5-codex"
	var prevTotal codexUsageBlock
	hasPrev := false

	br := bufio.NewReaderSize(f, 256*1024)
	lineNo := 0
	for {
		lineBytes, err := br.ReadBytes('\n')
		if len(lineBytes) > 0 {
			lineNo++
			var env struct {
				Timestamp any             `json:"timestamp"`
				Type      string          `json:"type"`
				Payload   json.RawMessage `json:"payload"`
			}
			if json.Unmarshal(lineBytes, &env) == nil {
				switch env.Type {
				case "turn_context", "session_meta":
					var meta struct {
						Model string `json:"model"`
					}
					if json.Unmarshal(env.Payload, &meta) == nil && meta.Model != "" {
						curModel = meta.Model
					}
				case "event_msg":
					var p struct {
						Type string `json:"type"`
						Info *struct {
							LastTokenUsage  *codexUsageBlock `json:"last_token_usage"`
							TotalTokenUsage *codexUsageBlock `json:"total_token_usage"`
						} `json:"info"`
						RateLimits *struct {
							Primary   *codexRateWindow `json:"primary"`
							Secondary *codexRateWindow `json:"secondary"`
						} `json:"rate_limits"`
					}
					if json.Unmarshal(env.Payload, &p) == nil && p.Type == "token_count" {
						ts := parseFlexibleTime(env.Timestamp)
						if ts == 0 {
							ts = fallbackTS
						}
						if p.RateLimits != nil && (p.RateLimits.Primary != nil || p.RateLimits.Secondary != nil) {
							q := &model.QuotaSnapshot{
								Provider:   "OpenAI Codex",
								GroupLabel: "Codex",
								PlanBadge:  "Codex",
								ShortLabel: "5小时",
								LongLabel:  "7天",
								Source:     "rate_limit",
								UpdatedAt:  ts,
							}
							if p.RateLimits.Primary != nil {
								q.ShortUsedPct = p.RateLimits.Primary.UsedPercent
								q.ShortResetAt = p.RateLimits.Primary.ResetsAt
								if p.RateLimits.Primary.WindowMinutes > 0 {
									if p.RateLimits.Primary.WindowMinutes >= 1440 {
										q.ShortLabel = fmt.Sprintf("%d天", p.RateLimits.Primary.WindowMinutes/1440)
									} else {
										q.ShortLabel = fmt.Sprintf("%d小时", max(1, p.RateLimits.Primary.WindowMinutes/60))
									}
								}
							}
							if p.RateLimits.Secondary != nil {
								q.LongUsedPct = p.RateLimits.Secondary.UsedPercent
								q.LongResetAt = p.RateLimits.Secondary.ResetsAt
								if p.RateLimits.Secondary.WindowMinutes >= 1440 {
									q.LongLabel = fmt.Sprintf("%d天", p.RateLimits.Secondary.WindowMinutes/1440)
								}
							}
							if ts >= latestQuotaTS {
								latestQuota = q
								latestQuotaTS = ts
							}
						}

						if p.Info == nil {
							break
						}

						// Skip duplicate cumulative snapshots
						if p.Info.TotalTokenUsage != nil && hasPrev && *p.Info.TotalTokenUsage == prevTotal {
							break
						}

						var delta codexUsageBlock
						if p.Info.LastTokenUsage != nil && (p.Info.LastTokenUsage.InputTokens > 0 || p.Info.LastTokenUsage.OutputTokens > 0) {
							delta = *p.Info.LastTokenUsage
						} else if p.Info.TotalTokenUsage != nil {
							tot := *p.Info.TotalTokenUsage
							if hasPrev && tot.InputTokens >= prevTotal.InputTokens {
								delta.InputTokens = tot.InputTokens - prevTotal.InputTokens
								delta.CachedInputTokens = tot.CachedInputTokens - prevTotal.CachedInputTokens
								delta.OutputTokens = tot.OutputTokens - prevTotal.OutputTokens
								delta.ReasoningOutputTokens = tot.ReasoningOutputTokens - prevTotal.ReasoningOutputTokens
							} else {
								delta = tot
							}
						}
						if p.Info.TotalTokenUsage != nil {
							prevTotal = *p.Info.TotalTokenUsage
							hasPrev = true
						}

						if delta.InputTokens <= 0 && delta.OutputTokens <= 0 {
							break
						}
						dispModel, prov := model.NormalizeModelAndProvider(curModel, "openai")
						cr := clampZero(delta.CachedInputTokens)
						reas := clampZero(delta.ReasoningOutputTokens)
						events = append(events, model.UsageEvent{
							EventID:             model.HashEventID("codex", filepath.Base(fpath), fmt.Sprintf("%d", lineNo), fmt.Sprintf("%d", ts)),
							Timestamp:           ts,
							Harness:             "codex",
							Provider:            prov,
							Model:               dispModel,
							RawModel:            curModel,
							UncachedInputTokens: clampZero(delta.InputTokens - cr),
							CacheReadTokens:     cr,
							OutputTokens:        clampZero(delta.OutputTokens - reas),
							ReasoningTokens:     reas,
							RequestCount:        1,
						})
					}
				}
			}
		}
		if err != nil {
			break
		}
	}
	return events, latestQuota, latestQuotaTS
}
