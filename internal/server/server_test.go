package server

import (
	"testing"
	"time"

	"loom_trace/internal/model"
)

func TestIdempotentIngestAndCacheHitRate(t *testing.T) {
	store, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	defer store.Close()

	code, _, err := store.CreateAdminPairCode("TestPC")
	if err != nil {
		t.Fatalf("CreateAdminPairCode: %v", err)
	}
	devID, _, status, err := store.ClaimPairCode(code, "Win-Dev", "DESKTOP-1", "windows", "amd64", "1.0.0")
	if err != nil || status != "claimed" {
		t.Fatalf("ClaimPairCode: %v (%s)", err, status)
	}

	now := time.Now().Unix()
	batch := model.IngestRequest{
		HarnessesDetected: []string{"antigravity", "claude-code", "zcode"},
		Events: []model.UsageEvent{
			{
				EventID:             model.HashEventID("antigravity", "conv1", "1"),
				Timestamp:           now - 3600,
				Harness:             "antigravity",
				Model:               "gemini-4-neon-medium",
				UncachedInputTokens: 2714,
				CacheReadTokens:     14753,
				OutputTokens:        298,
				RequestCount:        1,
				ToolCalls:           2,
				MCPCalls:            1,
				MCPTools:            map[string]int64{"mcp:dbx/query": 1},
			},
			{
				EventID:             model.HashEventID("zcode", "req1"),
				Timestamp:           now,
				Harness:             "zcode",
				Model:               "glm-5-3-flash-260828",
				UncachedInputTokens: 5611,
				CacheReadTokens:     8960,
				OutputTokens:        276,
				ReasoningTokens:     514,
				RequestCount:        1,
			},
		},
	}

	res1, err := store.IngestBatch(devID, batch)
	if err != nil {
		t.Fatalf("IngestBatch #1: %v", err)
	}
	if res1.Accepted != 2 || res1.Deduplicated != 0 {
		t.Fatalf("expected 2 accepted, got %+v", res1)
	}

	// Second identical ingest must be 100% deduplicated
	res2, err := store.IngestBatch(devID, batch)
	if err != nil {
		t.Fatalf("IngestBatch #2: %v", err)
	}
	if res2.Accepted != 0 || res2.Deduplicated != 2 {
		t.Fatalf("expected 0 accepted & 2 deduplicated, got %+v", res2)
	}

	dash, err := store.QueryDashboard(DashboardParams{
		Range:       "all",
		Granularity: "day",
		GroupBy:     "model",
		TZOffsetMin: 480,
	})
	if err != nil {
		t.Fatalf("QueryDashboard: %v", err)
	}

	wantInput := int64(2714 + 14753 + 5611 + 8960)
	wantOutput := int64(298 + 276 + 514)
	if dash.KPIs.InputTokens != wantInput {
		t.Fatalf("InputTokens = %d, want %d", dash.KPIs.InputTokens, wantInput)
	}
	if dash.KPIs.OutputTokens != wantOutput {
		t.Fatalf("OutputTokens = %d, want %d", dash.KPIs.OutputTokens, wantOutput)
	}
	if dash.KPIs.TotalTokens != wantInput+wantOutput {
		t.Fatalf("TotalTokens = %d, want %d", dash.KPIs.TotalTokens, wantInput+wantOutput)
	}
	if dash.KPIs.CacheHitRate <= 0 || dash.KPIs.CacheHitRate > 1.0 {
		t.Fatalf("invalid CacheHitRate: %f", dash.KPIs.CacheHitRate)
	}
	if dash.KPIs.MCPCalls != 1 || dash.KPIs.DistinctMCPTools != 1 {
		t.Fatalf("expected 1 MCP call & 1 tool, got %d / %d", dash.KPIs.MCPCalls, dash.KPIs.DistinctMCPTools)
	}
}

func TestModelNormalization(t *testing.T) {
	cases := []struct {
		raw      string
		hint     string
		wantMod  string
		wantProv string
	}{
		{"glm-5-3-flash-260828", "", "GLM-5.3-Flash", "zhipu"},
		{"deepseek-v4-1-flash-261017", "ark", "DeepSeek-V4.1-Flash", "deepseek"},
		{"gemini-4-neon-medium", "google", "Gemini-4-Neon-Medium", "google"},
		{"claude-opus-4-6", "anthropic", "Claude-Opus-4.6", "anthropic"},
		{"gpt-5-nano", "opencode", "GPT-5-Nano", "openai"},
	}
	for _, tc := range cases {
		m, p := model.NormalizeModelAndProvider(tc.raw, tc.hint)
		if m != tc.wantMod || p != tc.wantProv {
			t.Errorf("Normalize(%q) = (%q, %q), want (%q, %q)", tc.raw, m, p, tc.wantMod, tc.wantProv)
		}
	}
}
