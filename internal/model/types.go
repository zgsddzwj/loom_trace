package model

import (
	"crypto/sha256"
	"encoding/hex"
)

// UsageEvent represents a single normalized, orthogonal LLM inference turn.
//
// Orthogonal Token Invariant (prevents double-counting or >100% cache hit rates):
//   TotalInput  = UncachedInputTokens + CacheReadTokens + CacheWriteTokens
//   TotalOutput = OutputTokens + ReasoningTokens
//   TotalTokens = TotalInput + TotalOutput
//   CacheHitRate = CacheReadTokens / TotalInput (when TotalInput > 0)
type UsageEvent struct {
	EventID             string           `json:"event_id"`
	Timestamp           int64            `json:"timestamp"`
	Harness             string           `json:"harness"`
	Provider            string           `json:"provider"`
	Model               string           `json:"model"`
	RawModel            string           `json:"raw_model,omitempty"`
	UncachedInputTokens int64            `json:"uncached_input_tokens"`
	CacheReadTokens     int64            `json:"cache_read_tokens"`
	CacheWriteTokens    int64            `json:"cache_write_tokens"`
	OutputTokens        int64            `json:"output_tokens"`
	ReasoningTokens     int64            `json:"reasoning_tokens"`
	RequestCount        int64            `json:"request_count"`
	ToolCalls           int64            `json:"tool_calls"`
	MCPCalls            int64            `json:"mcp_calls"`
	MCPTools            map[string]int64 `json:"mcp_tools,omitempty"`
	CostUSD             float64          `json:"cost_usd"`
	IsEstimated         bool             `json:"is_estimated,omitempty"`
}

func (e UsageEvent) TotalInput() int64 {
	return e.UncachedInputTokens + e.CacheReadTokens + e.CacheWriteTokens
}

func (e UsageEvent) TotalOutput() int64 {
	return e.OutputTokens + e.ReasoningTokens
}

func (e UsageEvent) TotalTokens() int64 {
	return e.TotalInput() + e.TotalOutput()
}

// HashEventID creates a deterministic 32-char hex EventID from harness + source identifier.
func HashEventID(parts ...string) string {
	h := sha256.New()
	for i, p := range parts {
		if i > 0 {
			h.Write([]byte{0})
		}
		h.Write([]byte(p))
	}
	return hex.EncodeToString(h.Sum(nil))[:32]
}

// QuotaSnapshot represents a short/long window subscription quota readout.
type QuotaSnapshot struct {
	ID           string  `json:"id,omitempty"`
	DeviceID     string  `json:"device_id,omitempty"`
	Provider     string  `json:"provider"`
	GroupLabel   string  `json:"group_label"`
	PlanBadge    string  `json:"plan_badge"`
	ShortLabel   string  `json:"short_label"`
	ShortUsedPct float64 `json:"short_used_pct"`
	ShortResetAt int64   `json:"short_reset_at,omitempty"`
	LongLabel    string  `json:"long_label"`
	LongUsedPct  float64 `json:"long_used_pct"`
	LongResetAt  int64   `json:"long_reset_at,omitempty"`
	Source       string  `json:"source"` // "cli" | "rate_limit" | "plan_rule" | "rolling"
	UpdatedAt    int64   `json:"updated_at"`
}

// QuotaRule is a user-configurable rolling token cap for a harness/model filter.
type QuotaRule struct {
	ID               string `json:"id"`
	Title            string `json:"title"`
	HarnessFilter    string `json:"harness_filter"`
	ModelFilter      string `json:"model_filter"`
	PlanBadge        string `json:"plan_badge"`
	ShortWindowHours int    `json:"short_window_hours"`
	ShortTokenLimit  int64  `json:"short_token_limit"`
	LongWindowHours  int    `json:"long_window_hours"`
	LongTokenLimit   int64  `json:"long_token_limit"`
	Enabled          bool   `json:"enabled"`
	UpdatedAt        int64  `json:"updated_at"`
}

// DeviceInfo describes a paired collector device.
type DeviceInfo struct {
	ID              string   `json:"id"`
	Name            string   `json:"name"`
	Hostname        string   `json:"hostname"`
	OS              string   `json:"os"`
	Arch            string   `json:"arch"`
	Harnesses       []string `json:"harnesses"`
	AgentVersion    string   `json:"agent_version"`
	LastSeenAt      int64    `json:"last_seen_at"`
	LastSyncEvents  int64    `json:"last_sync_events"`
	TotalEvents     int64    `json:"total_events"`
	CreatedAt       int64    `json:"created_at"`
	Online          bool     `json:"online"`
}

// IngestRequest is sent by loom-agent to POST /api/v1/ingest.
type IngestRequest struct {
	Events            []UsageEvent    `json:"events"`
	Quotas            []QuotaSnapshot `json:"quotas,omitempty"`
	HarnessesDetected []string        `json:"harnesses_detected,omitempty"`
	AgentVersion      string          `json:"agent_version,omitempty"`
}

// IngestResponse is returned by POST /api/v1/ingest.
type IngestResponse struct {
	Accepted     int   `json:"accepted"`
	Deduplicated int   `json:"deduplicated"`
	TotalStored  int64 `json:"total_stored"`
}
