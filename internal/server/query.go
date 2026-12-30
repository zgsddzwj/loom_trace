package server

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"loom_trace/internal/model"
)

type DashboardParams struct {
	Range            string   // today | 7d | 30d | 90d | 1y | all | custom
	StartDate        string   // YYYY-MM-DD (local tz)
	EndDate          string   // YYYY-MM-DD (local tz)
	Granularity      string   // hour | day | week | month
	GroupBy          string   // model | harness | device | provider
	Devices          []string // device IDs
	Harnesses        []string // harness IDs
	Models           []string // model names
	IncludeEstimated bool
	TZOffsetMin      int    // default 480 (Asia/Shanghai)
	DrillDate        string // YYYY-MM-DD for 24h profile (defaults to today)
}

type FilterOption struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

type FilterOptions struct {
	Devices   []FilterOption `json:"devices"`
	Harnesses []FilterOption `json:"harnesses"`
	Models    []FilterOption `json:"models"`
	MinDate   string         `json:"min_date"`
	MaxDate   string         `json:"max_date"`
}

type PeakDay struct {
	Date   string `json:"date"`
	Tokens int64  `json:"tokens"`
}

type PeakHour struct {
	HourLabel string `json:"hour_label"`
	Tokens    int64  `json:"tokens"`
}

type KPIBlock struct {
	TotalTokens         int64    `json:"total_tokens"`
	InputTokens         int64    `json:"input_tokens"`
	UncachedInputTokens int64    `json:"uncached_input_tokens"`
	CacheReadTokens     int64    `json:"cache_read_tokens"`
	CacheWriteTokens    int64    `json:"cache_write_tokens"`
	OutputTokens        int64    `json:"output_tokens"`
	ReasoningTokens     int64    `json:"reasoning_tokens"`
	CacheHitRate        float64  `json:"cache_hit_rate"`
	ActiveDays          int      `json:"active_days"`
	SpanDays            int      `json:"span_days"`
	ActiveHours         int      `json:"active_hours"`
	PeakDay             PeakDay  `json:"peak_day"`
	PeakHour            PeakHour `json:"peak_hour"`
	RequestCount        int64    `json:"request_count"`
	ToolCalls           int64    `json:"tool_calls"`
	MCPCalls            int64    `json:"mcp_calls"`
	DistinctMCPTools    int      `json:"distinct_mcp_tools"`
	DistinctTools       int      `json:"distinct_tools"`
	EstCostUSD          float64  `json:"est_cost_usd"`
	DailyAvgTokens      int64    `json:"daily_avg_tokens"`
}

type TrendSeriesItem struct {
	Name          string    `json:"name"`
	Key           string    `json:"key"`
	Total         int64     `json:"total"`
	DataTotal     []int64   `json:"data_total"`
	DataInput     []int64   `json:"data_input"`
	DataOutput    []int64   `json:"data_output"`
	DataCache     []int64   `json:"data_cache"`
	DataReasoning []int64   `json:"data_reasoning"`
	DataCost      []float64 `json:"data_cost"`
}

type TrendPayload struct {
	Buckets []string          `json:"buckets"`
	Series  []TrendSeriesItem `json:"series"`
}

type BreakdownItem struct {
	Key             string  `json:"key"`
	Label           string  `json:"label"`
	TotalTokens     int64   `json:"total_tokens"`
	InputTokens     int64   `json:"input_tokens"`
	OutputTokens    int64   `json:"output_tokens"`
	CacheReadTokens int64   `json:"cache_read_tokens"`
	ReasoningTokens int64   `json:"reasoning_tokens"`
	CacheHitRate    float64 `json:"cache_hit_rate"`
	RequestCount    int64   `json:"request_count"`
	ToolCalls       int64   `json:"tool_calls"`
	MCPCalls        int64   `json:"mcp_calls"`
	CostUSD         float64 `json:"cost_usd"`
	SharePct        float64 `json:"share_pct"`
}

type DailyIOCachePoint struct {
	Date            string  `json:"date"`
	InputTokens     int64   `json:"input_tokens"`
	OutputTokens    int64   `json:"output_tokens"`
	CacheReadTokens int64   `json:"cache_read_tokens"`
	CacheHitRate    float64 `json:"cache_hit_rate"`
}

type HeatmapDay struct {
	Date         string `json:"date"`
	TotalTokens  int64  `json:"total_tokens"`
	RequestCount int64  `json:"request_count"`
}

type HourlyBucket struct {
	Hour         int    `json:"hour"`
	Date         string `json:"date,omitempty"`
	Label        string `json:"label,omitempty"`
	Tokens       int64  `json:"tokens"`
	Requests     int64  `json:"requests"`
	Avg30dTokens int64  `json:"avg_30d_tokens"`
}

type HourlySummary struct {
	BusiestHour        int    `json:"busiest_hour"`
	BusiestDate        string `json:"busiest_date,omitempty"`
	BusiestTokens      int64  `json:"busiest_tokens"`
	ActiveHoursCount   int    `json:"active_hours_count"`
	ElapsedHours       int    `json:"elapsed_hours"`
	AvgPerActiveHour   int64  `json:"avg_per_active_hour"`
	ReqPerActiveHour   int64  `json:"req_per_active_hour"`
	Above30dAvgCount   int    `json:"above_30d_avg_count"`
	TotalDayTokens     int64  `json:"total_day_tokens"`
	TotalDayRequests   int64  `json:"total_day_requests"`
}

type HourlyProfile struct {
	TargetDate  string         `json:"target_date"`
	Mode        string         `json:"mode,omitempty"` // "day" | "rolling_24h"
	IsToday     bool           `json:"is_today"`
	CurrentHour int            `json:"current_hour"`
	Hours       []HourlyBucket `json:"hours"`
	Summary     HourlySummary  `json:"summary"`
}

type TopToolItem struct {
	ToolName  string `json:"tool_name"`
	IsMCP     bool   `json:"is_mcp"`
	CallCount int64  `json:"call_count"`
	Harness   string `json:"harness"`
}

type DashboardResponse struct {
	RangeStart      string                 `json:"range_start"`
	RangeEnd        string                 `json:"range_end"`
	TodayTokens     int64                  `json:"today_tokens"`
	TodayRequests   int64                  `json:"today_requests"`
	FilterOptions   FilterOptions          `json:"filter_options"`
	KPIs            KPIBlock               `json:"kpis"`
	TrendSeries     TrendPayload           `json:"trend_series"`
	Breakdown       []BreakdownItem        `json:"breakdown"`
	DailyIOCache    []DailyIOCachePoint    `json:"daily_io_cache"`
	CalendarHeatmap []HeatmapDay           `json:"calendar_heatmap"`
	HourlyProfile   HourlyProfile          `json:"hourly_profile"`
	TopTools        []TopToolItem          `json:"top_tools"`
	Quotas          []model.QuotaSnapshot  `json:"quotas"`
	Devices         []model.DeviceInfo     `json:"devices"`
	SyncedAt        int64                  `json:"synced_at"`
}

func (s *Store) QueryDashboard(p DashboardParams) (DashboardResponse, error) {
	if p.TZOffsetMin == 0 {
		p.TZOffsetMin = 480
	}
	tzSec := int64(p.TZOffsetMin) * 60
	loc := time.FixedZone("LOCAL", p.TZOffsetMin*60)
	nowUTC := time.Now().UTC()
	nowLocal := nowUTC.In(loc)
	todayStr := nowLocal.Format("2006-01-02")

	devices, err := s.ListDevices()
	if err != nil {
		return DashboardResponse{}, err
	}
	devNameMap := make(map[string]string, len(devices))
	for _, d := range devices {
		devNameMap[d.ID] = d.Name
	}

	// Build filter options across all stored data
	filterOpts, err := s.loadFilterOptions(devices, tzSec)
	if err != nil {
		return DashboardResponse{}, err
	}

	// Resolve time window [startTS, endTS) in UTC epoch seconds
	startTS, endTS, rangeStartStr, rangeEndStr := resolveTimeRange(p, nowLocal, loc, filterOpts.MinDate, filterOpts.MaxDate)

	// Build common WHERE clause for non-time filters
	dimWhere, dimArgs := buildDimensionFilter(p)

	// Fetch filtered rows in the selected range
	whereParts := []string{"1=1"}
	args := make([]any, 0, len(dimArgs)+2)
	if startTS > 0 {
		whereParts = append(whereParts, "hour_ts >= ?")
		args = append(args, startTS)
	}
	if endTS > 0 {
		whereParts = append(whereParts, "hour_ts < ?")
		args = append(args, endTS)
	}
	if dimWhere != "" {
		whereParts = append(whereParts, dimWhere)
		args = append(args, dimArgs...)
	}

	type rawRow struct {
		hourTS     int64
		deviceID   string
		harness    string
		provider   string
		model      string
		uncachedIn int64
		cacheRead  int64
		cacheWrite int64
		output     int64
		reasoning  int64
		requests   int64
		toolCalls  int64
		mcpCalls   int64
		costUSD    float64
	}

	sqlStr := fmt.Sprintf(`
		SELECT hour_ts, device_id, harness, provider, model,
		       uncached_input_tokens, cache_read_tokens, cache_write_tokens,
		       output_tokens, reasoning_tokens, request_count, tool_calls, mcp_calls, cost_usd
		FROM usage_hourly
		WHERE %s
		ORDER BY hour_ts ASC
	`, strings.Join(whereParts, " AND "))

	rows, err := s.db.Query(sqlStr, args...)
	if err != nil {
		return DashboardResponse{}, err
	}
	defer rows.Close()

	var allRows []rawRow
	for rows.Next() {
		var r rawRow
		if err := rows.Scan(
			&r.hourTS, &r.deviceID, &r.harness, &r.provider, &r.model,
			&r.uncachedIn, &r.cacheRead, &r.cacheWrite,
			&r.output, &r.reasoning, &r.requests, &r.toolCalls, &r.mcpCalls, &r.costUSD,
		); err != nil {
			return DashboardResponse{}, err
		}
		allRows = append(allRows, r)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return DashboardResponse{}, err
	}
	rows.Close()

	// Accumulate KPIs, trend buckets, breakdown, daily IO/cache
	var kpi KPIBlock
	activeDayTokens := make(map[string]int64)
	activeHourTokens := make(map[int64]int64)
	dailyIO := make(map[string]*DailyIOCachePoint)

	type aggGroup struct {
		key         string
		label       string
		total       int64
		input       int64
		output      int64
		cacheRead   int64
		reasoning   int64
		requests    int64
		toolCalls   int64
		mcpCalls    int64
		costUSD     float64
	}
	breakdownMap := make(map[string]*aggGroup)

	// Trend accumulation: bucket -> groupKey -> metrics
	type cellMetrics struct {
		total     int64
		input     int64
		output    int64
		cacheRead int64
		reasoning int64
		cost      float64
	}
	bucketSet := make(map[string]struct{})
	trendCells := make(map[string]map[string]*cellMetrics) // groupKey -> bucket -> metrics
	groupLabels := make(map[string]string)

	gran := p.Granularity
	if gran == "" {
		if p.Range == "today" || p.Range == "yesterday" || p.Range == "24h" || (p.Range == "custom" && p.StartDate != "" && p.StartDate == p.EndDate) {
			gran = "hour"
		} else {
			gran = "day"
		}
	}
	groupBy := p.GroupBy
	if groupBy == "" {
		groupBy = "model"
	}

	for _, r := range allRows {
		inTok := r.uncachedIn + r.cacheRead + r.cacheWrite
		outTok := r.output + r.reasoning
		totTok := inTok + outTok

		kpi.UncachedInputTokens += r.uncachedIn
		kpi.CacheReadTokens += r.cacheRead
		kpi.CacheWriteTokens += r.cacheWrite
		kpi.InputTokens += inTok
		kpi.OutputTokens += outTok
		kpi.ReasoningTokens += r.reasoning
		kpi.TotalTokens += totTok
		kpi.RequestCount += r.requests
		kpi.ToolCalls += r.toolCalls
		kpi.MCPCalls += r.mcpCalls
		kpi.EstCostUSD += r.costUSD

		localT := time.Unix(r.hourTS, 0).In(loc)
		dayStr := localT.Format("2006-01-02")
		activeDayTokens[dayStr] += totTok
		activeHourTokens[r.hourTS] += totTok

		// Daily IO & Cache
		dio, ok := dailyIO[dayStr]
		if !ok {
			dio = &DailyIOCachePoint{Date: dayStr}
			dailyIO[dayStr] = dio
		}
		dio.InputTokens += inTok
		dio.OutputTokens += outTok
		dio.CacheReadTokens += r.cacheRead

		// Bucket key by granularity
		var bKey string
		switch gran {
		case "hour":
			bKey = localT.Format("01-02 15:00")
		case "week":
			y, w := localT.ISOWeek()
			bKey = fmt.Sprintf("%d-W%02d", y, w)
		case "month":
			bKey = localT.Format("2006-01")
		default:
			bKey = dayStr
		}
		bucketSet[bKey] = struct{}{}

		// Group key & label
		var gKey, gLabel string
		switch groupBy {
		case "harness":
			gKey = r.harness
			gLabel = model.HarnessDisplayName(r.harness)
		case "device":
			gKey = r.deviceID
			if n, ok := devNameMap[r.deviceID]; ok && n != "" {
				gLabel = n
			} else {
				gLabel = r.deviceID
			}
		case "provider":
			gKey = r.provider
			gLabel = strings.ToUpper(r.provider[:1]) + r.provider[1:]
		default:
			gKey = r.model
			gLabel = r.model
		}
		groupLabels[gKey] = gLabel

		bg, ok := breakdownMap[gKey]
		if !ok {
			bg = &aggGroup{key: gKey, label: gLabel}
			breakdownMap[gKey] = bg
		}
		bg.total += totTok
		bg.input += inTok
		bg.output += outTok
		bg.cacheRead += r.cacheRead
		bg.reasoning += r.reasoning
		bg.requests += r.requests
		bg.toolCalls += r.toolCalls
		bg.mcpCalls += r.mcpCalls
		bg.costUSD += r.costUSD

		if _, ok := trendCells[gKey]; !ok {
			trendCells[gKey] = make(map[string]*cellMetrics)
		}
		cm, ok := trendCells[gKey][bKey]
		if !ok {
			cm = &cellMetrics{}
			trendCells[gKey][bKey] = cm
		}
		cm.total += totTok
		cm.input += inTok
		cm.output += outTok
		cm.cacheRead += r.cacheRead
		cm.reasoning += r.reasoning
		cm.cost += r.costUSD
	}

	if kpi.InputTokens > 0 {
		kpi.CacheHitRate = float64(kpi.CacheReadTokens) / float64(kpi.InputTokens)
		if kpi.CacheHitRate > 1.0 {
			kpi.CacheHitRate = 1.0
		}
	}
	kpi.ActiveDays = len(activeDayTokens)
	kpi.ActiveHours = len(activeHourTokens)
	for dStr, tok := range activeDayTokens {
		if tok > kpi.PeakDay.Tokens {
			kpi.PeakDay = PeakDay{Date: dStr, Tokens: tok}
		}
	}
	for hTS, tok := range activeHourTokens {
		if tok > kpi.PeakHour.Tokens {
			lt := time.Unix(hTS, 0).In(loc)
			kpi.PeakHour = PeakHour{HourLabel: lt.Format("2006-01-02 15:00"), Tokens: tok}
		}
	}
	kpi.SpanDays = computeSpanDays(rangeStartStr, rangeEndStr)
	if kpi.SpanDays < kpi.ActiveDays {
		kpi.SpanDays = kpi.ActiveDays
	}
	if kpi.SpanDays > 0 {
		kpi.DailyAvgTokens = kpi.TotalTokens / int64(kpi.SpanDays)
	}

	// Build sorted breakdown
	breakdown := make([]BreakdownItem, 0, len(breakdownMap))
	for _, bg := range breakdownMap {
		share := 0.0
		if kpi.TotalTokens > 0 {
			share = math.Round(float64(bg.total)*10000.0/float64(kpi.TotalTokens)) / 100.0
		}
		chr := 0.0
		if bg.input > 0 {
			chr = float64(bg.cacheRead) / float64(bg.input)
		}
		breakdown = append(breakdown, BreakdownItem{
			Key:             bg.key,
			Label:           bg.label,
			TotalTokens:     bg.total,
			InputTokens:     bg.input,
			OutputTokens:    bg.output,
			CacheReadTokens: bg.cacheRead,
			ReasoningTokens: bg.reasoning,
			CacheHitRate:    chr,
			RequestCount:    bg.requests,
			ToolCalls:       bg.toolCalls,
			MCPCalls:        bg.mcpCalls,
			CostUSD:         math.Round(bg.costUSD*10000) / 10000,
			SharePct:        share,
		})
	}
	sort.Slice(breakdown, func(i, j int) bool { return breakdown[i].TotalTokens > breakdown[j].TotalTokens })

	// Build trend buckets (fill continuous date buckets for day granularity if span <= 400 days)
	buckets := buildSortedBuckets(bucketSet, gran, rangeStartStr, rangeEndStr)

	// Top 10 series + "其他"
	maxSeries := 10
	trendSeries := make([]TrendSeriesItem, 0, minInt(len(breakdown), maxSeries+1))
	otherMap := make(map[string]*cellMetrics)
	var otherTotal int64

	for idx, b := range breakdown {
		if idx < maxSeries {
			item := TrendSeriesItem{
				Name:          b.Label,
				Key:           b.Key,
				Total:         b.TotalTokens,
				DataTotal:     make([]int64, len(buckets)),
				DataInput:     make([]int64, len(buckets)),
				DataOutput:    make([]int64, len(buckets)),
				DataCache:     make([]int64, len(buckets)),
				DataReasoning: make([]int64, len(buckets)),
				DataCost:      make([]float64, len(buckets)),
			}
			cmMap := trendCells[b.Key]
			for bi, bk := range buckets {
				if cm, ok := cmMap[bk]; ok {
					item.DataTotal[bi] = cm.total
					item.DataInput[bi] = cm.input
					item.DataOutput[bi] = cm.output
					item.DataCache[bi] = cm.cacheRead
					item.DataReasoning[bi] = cm.reasoning
					item.DataCost[bi] = math.Round(cm.cost*10000) / 10000
				}
			}
			trendSeries = append(trendSeries, item)
		} else {
			otherTotal += b.TotalTokens
			for bk, cm := range trendCells[b.Key] {
				om, ok := otherMap[bk]
				if !ok {
					om = &cellMetrics{}
					otherMap[bk] = om
				}
				om.total += cm.total
				om.input += cm.input
				om.output += cm.output
				om.cacheRead += cm.cacheRead
				om.reasoning += cm.reasoning
				om.cost += cm.cost
			}
		}
	}
	if otherTotal > 0 {
		item := TrendSeriesItem{
			Name:          "其他",
			Key:           "__other__",
			Total:         otherTotal,
			DataTotal:     make([]int64, len(buckets)),
			DataInput:     make([]int64, len(buckets)),
			DataOutput:    make([]int64, len(buckets)),
			DataCache:     make([]int64, len(buckets)),
			DataReasoning: make([]int64, len(buckets)),
			DataCost:      make([]float64, len(buckets)),
		}
		for bi, bk := range buckets {
			if cm, ok := otherMap[bk]; ok {
				item.DataTotal[bi] = cm.total
				item.DataInput[bi] = cm.input
				item.DataOutput[bi] = cm.output
				item.DataCache[bi] = cm.cacheRead
				item.DataReasoning[bi] = cm.reasoning
				item.DataCost[bi] = math.Round(cm.cost*10000) / 10000
			}
		}
		trendSeries = append(trendSeries, item)
	}

	// Sorted Daily IO & Cache points
	dailyIOList := make([]DailyIOCachePoint, 0, len(dailyIO))
	for _, pt := range dailyIO {
		if pt.InputTokens > 0 {
			pt.CacheHitRate = math.Round(float64(pt.CacheReadTokens)*1000.0/float64(pt.InputTokens)) / 10.0 // 0..100%
			if pt.CacheHitRate > 100 {
				pt.CacheHitRate = 100
			}
		}
		dailyIOList = append(dailyIOList, *pt)
	}
	sort.Slice(dailyIOList, func(i, j int) bool { return dailyIOList[i].Date < dailyIOList[j].Date })

	// Calendar heatmap (full 365 days ending today, respecting device/harness/model filters)
	heatmap, err := s.queryCalendarHeatmap(p, nowLocal, loc, tzSec)
	if err != nil {
		return DashboardResponse{}, err
	}

	// 24-hour profile: rolling 24h when range=="24h" (and no explicit drill_date),
	// or automatically aligned to yesterday / single custom date / drill_date / today.
	var hourlyProfile HourlyProfile
	if p.Range == "24h" && p.DrillDate == "" {
		hourlyProfile, err = s.queryRolling24hProfile(p, nowLocal, loc)
	} else {
		drillDate := p.DrillDate
		if drillDate == "" {
			if p.Range == "yesterday" {
				drillDate = nowLocal.AddDate(0, 0, -1).Format("2006-01-02")
			} else if p.Range == "custom" && p.StartDate != "" && p.StartDate == p.EndDate {
				drillDate = p.StartDate
			} else {
				drillDate = todayStr
			}
		}
		hourlyProfile, err = s.queryHourlyProfile(p, drillDate, todayStr, nowLocal, loc)
	}
	if err != nil {
		return DashboardResponse{}, err
	}

	// Today's headline tokens & requests (always today in local tz, honoring device/harness/model filters)
	todayTokens, todayReqs, _ := s.queryTodayTotals(p, todayStr, loc)

	// Top MCP & general tools
	topTools, distinctMCP, distinctAll, _ := s.queryTopTools(p, startTS, endTS)
	kpi.DistinctMCPTools = distinctMCP
	kpi.DistinctTools = distinctAll
	kpi.EstCostUSD = math.Round(kpi.EstCostUSD*100) / 100

	// Merged quotas (CLI/rate-limit snapshots + custom rules + smart active-harness rolling windows)
	quotas, _ := s.queryMergedQuotas(nowUTC.Unix())

	return DashboardResponse{
		RangeStart:      rangeStartStr,
		RangeEnd:        rangeEndStr,
		TodayTokens:     todayTokens,
		TodayRequests:   todayReqs,
		FilterOptions:   filterOpts,
		KPIs:            kpi,
		TrendSeries:     TrendPayload{Buckets: buckets, Series: trendSeries},
		Breakdown:       breakdown,
		DailyIOCache:    dailyIOList,
		CalendarHeatmap: heatmap,
		HourlyProfile:   hourlyProfile,
		TopTools:        topTools,
		Quotas:          quotas,
		Devices:         devices,
		SyncedAt:        nowUTC.Unix(),
	}, nil
}

func (s *Store) loadFilterOptions(devices []model.DeviceInfo, tzSec int64) (FilterOptions, error) {
	opts := FilterOptions{
		Devices:   make([]FilterOption, 0, len(devices)),
		Harnesses: make([]FilterOption, 0),
		Models:    make([]FilterOption, 0),
	}
	for _, d := range devices {
		opts.Devices = append(opts.Devices, FilterOption{Value: d.ID, Label: d.Name})
	}

	hRows, err := s.db.Query(`SELECT harness, SUM(uncached_input_tokens+cache_read_tokens+cache_write_tokens+output_tokens+reasoning_tokens) AS tot FROM usage_hourly GROUP BY harness ORDER BY tot DESC`)
	if err == nil {
		defer hRows.Close()
		for hRows.Next() {
			var h string
			var tot int64
			if err := hRows.Scan(&h, &tot); err == nil {
				opts.Harnesses = append(opts.Harnesses, FilterOption{Value: h, Label: model.HarnessDisplayName(h)})
			}
		}
	}

	mRows, err := s.db.Query(`SELECT model, SUM(uncached_input_tokens+cache_read_tokens+cache_write_tokens+output_tokens+reasoning_tokens) AS tot FROM usage_hourly GROUP BY model ORDER BY tot DESC`)
	if err == nil {
		defer mRows.Close()
		for mRows.Next() {
			var m string
			var tot int64
			if err := mRows.Scan(&m, &tot); err == nil {
				opts.Models = append(opts.Models, FilterOption{Value: m, Label: m})
			}
		}
	}

	var minTS, maxTS int64
	_ = s.db.QueryRow(`SELECT COALESCE(MIN(hour_ts), 0), COALESCE(MAX(hour_ts), 0) FROM usage_hourly`).Scan(&minTS, &maxTS)
	if minTS > 0 {
		opts.MinDate = time.Unix(minTS+tzSec, 0).UTC().Format("2006-01-02")
		opts.MaxDate = time.Unix(maxTS+tzSec, 0).UTC().Format("2006-01-02")
	}
	return opts, nil
}

func resolveTimeRange(p DashboardParams, nowLocal time.Time, loc *time.Location, minDate, maxDate string) (startTS, endTS int64, startStr, endStr string) {
	todayStart := time.Date(nowLocal.Year(), nowLocal.Month(), nowLocal.Day(), 0, 0, 0, 0, loc)
	tomorrowStart := todayStart.AddDate(0, 0, 1)

	switch p.Range {
	case "today":
		return todayStart.Unix(), tomorrowStart.Unix(), todayStart.Format("2006-01-02"), todayStart.Format("2006-01-02")
	case "yesterday":
		st := todayStart.AddDate(0, 0, -1)
		return st.Unix(), todayStart.Unix(), st.Format("2006-01-02"), st.Format("2006-01-02")
	case "24h":
		curHourStart := time.Date(nowLocal.Year(), nowLocal.Month(), nowLocal.Day(), nowLocal.Hour(), 0, 0, 0, loc)
		st := curHourStart.Add(-23 * time.Hour)
		et := curHourStart.Add(1 * time.Hour)
		return st.Unix(), et.Unix(), st.Format("01-02 15:00"), nowLocal.Format("01-02 15:04")
	case "7d":
		st := todayStart.AddDate(0, 0, -6)
		return st.Unix(), tomorrowStart.Unix(), st.Format("2006-01-02"), todayStart.Format("2006-01-02")
	case "30d":
		st := todayStart.AddDate(0, 0, -29)
		return st.Unix(), tomorrowStart.Unix(), st.Format("2006-01-02"), todayStart.Format("2006-01-02")
	case "90d":
		st := todayStart.AddDate(0, 0, -89)
		return st.Unix(), tomorrowStart.Unix(), st.Format("2006-01-02"), todayStart.Format("2006-01-02")
	case "1y":
		st := todayStart.AddDate(-1, 0, 1)
		return st.Unix(), tomorrowStart.Unix(), st.Format("2006-01-02"), todayStart.Format("2006-01-02")
	case "custom":
		st, err1 := time.ParseInLocation("2006-01-02", p.StartDate, loc)
		et, err2 := time.ParseInLocation("2006-01-02", p.EndDate, loc)
		if err1 == nil && err2 == nil && !et.Before(st) {
			return st.Unix(), et.AddDate(0, 0, 1).Unix(), st.Format("2006-01-02"), et.Format("2006-01-02")
		}
		st = todayStart.AddDate(0, 0, -29)
		return st.Unix(), tomorrowStart.Unix(), st.Format("2006-01-02"), todayStart.Format("2006-01-02")
	default: // "all"
		if minDate == "" {
			minDate = todayStart.Format("2006-01-02")
		}
		if maxDate == "" {
			maxDate = todayStart.Format("2006-01-02")
		}
		return 0, 0, minDate, maxDate
	}
}

func buildDimensionFilter(p DashboardParams) (string, []any) {
	var parts []string
	var args []any

	if !p.IncludeEstimated {
		parts = append(parts, "is_estimated = 0")
	}
	if len(p.Devices) > 0 {
		ph := make([]string, len(p.Devices))
		for i, v := range p.Devices {
			ph[i] = "?"
			args = append(args, v)
		}
		parts = append(parts, "device_id IN ("+strings.Join(ph, ",")+")")
	}
	if len(p.Harnesses) > 0 {
		ph := make([]string, len(p.Harnesses))
		for i, v := range p.Harnesses {
			ph[i] = "?"
			args = append(args, strings.ToLower(v))
		}
		parts = append(parts, "harness IN ("+strings.Join(ph, ",")+")")
	}
	if len(p.Models) > 0 {
		ph := make([]string, len(p.Models))
		for i, v := range p.Models {
			ph[i] = "?"
			args = append(args, v)
		}
		parts = append(parts, "model IN ("+strings.Join(ph, ",")+")")
	}
	return strings.Join(parts, " AND "), args
}

func (s *Store) queryCalendarHeatmap(p DashboardParams, nowLocal time.Time, loc *time.Location, tzSec int64) ([]HeatmapDay, error) {
	todayStart := time.Date(nowLocal.Year(), nowLocal.Month(), nowLocal.Day(), 0, 0, 0, 0, loc)
	yearStart := todayStart.AddDate(0, 0, -364)
	dimWhere, dimArgs := buildDimensionFilter(p)

	where := "hour_ts >= ?"
	args := []any{yearStart.Unix()}
	if dimWhere != "" {
		where += " AND " + dimWhere
		args = append(args, dimArgs...)
	}

	q := fmt.Sprintf(`
		SELECT strftime('%%Y-%%m-%%d', hour_ts + %d, 'unixepoch') AS d,
		       SUM(uncached_input_tokens+cache_read_tokens+cache_write_tokens+output_tokens+reasoning_tokens) AS tot,
		       SUM(request_count) AS reqs
		FROM usage_hourly
		WHERE %s
		GROUP BY d
		ORDER BY d ASC
	`, tzSec, where)

	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]HeatmapDay, 0)
	for rows.Next() {
		var h HeatmapDay
		if err := rows.Scan(&h.Date, &h.TotalTokens, &h.RequestCount); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

func (s *Store) queryHourlyProfile(p DashboardParams, drillDate, todayStr string, nowLocal time.Time, loc *time.Location) (HourlyProfile, error) {
	targetDay, err := time.ParseInLocation("2006-01-02", drillDate, loc)
	if err != nil {
		targetDay = time.Date(nowLocal.Year(), nowLocal.Month(), nowLocal.Day(), 0, 0, 0, 0, loc)
		drillDate = targetDay.Format("2006-01-02")
	}
	dayStart := targetDay.Unix()
	dayEnd := targetDay.AddDate(0, 0, 1).Unix()
	avgStart := targetDay.AddDate(0, 0, -30).Unix()

	dimWhere, dimArgs := buildDimensionFilter(p)
	tzSec := int64(p.TZOffsetMin) * 60

	// 1. Target day hourly tokens & requests
	whereDay := "hour_ts >= ? AND hour_ts < ?"
	argsDay := []any{dayStart, dayEnd}
	if dimWhere != "" {
		whereDay += " AND " + dimWhere
		argsDay = append(argsDay, dimArgs...)
	}

	hours := make([]HourlyBucket, 24)
	for i := 0; i < 24; i++ {
		hours[i].Hour = i
		hours[i].Date = drillDate
		hours[i].Label = fmt.Sprintf("%d时", i)
	}

	qDay := fmt.Sprintf(`
		SELECT CAST(strftime('%%H', hour_ts + %d, 'unixepoch') AS INTEGER) AS hr,
		       SUM(uncached_input_tokens+cache_read_tokens+cache_write_tokens+output_tokens+reasoning_tokens) AS tot,
		       SUM(request_count) AS reqs
		FROM usage_hourly
		WHERE %s
		GROUP BY hr
	`, tzSec, whereDay)

	rows, err := s.db.Query(qDay, argsDay...)
	if err != nil {
		return HourlyProfile{}, err
	}
	for rows.Next() {
		var hr int
		var tot, reqs int64
		if err := rows.Scan(&hr, &tot, &reqs); err == nil && hr >= 0 && hr < 24 {
			hours[hr].Tokens = tot
			hours[hr].Requests = reqs
		}
	}
	rows.Close()

	// 2. Trailing 30-day same-hour average
	whereAvg := "hour_ts >= ? AND hour_ts < ?"
	argsAvg := []any{avgStart, dayStart}
	if dimWhere != "" {
		whereAvg += " AND " + dimWhere
		argsAvg = append(argsAvg, dimArgs...)
	}

	qAvg := fmt.Sprintf(`
		SELECT CAST(strftime('%%H', hour_ts + %d, 'unixepoch') AS INTEGER) AS hr,
		       SUM(uncached_input_tokens+cache_read_tokens+cache_write_tokens+output_tokens+reasoning_tokens) AS tot
		FROM usage_hourly
		WHERE %s
		GROUP BY hr
	`, tzSec, whereAvg)

	rowsAvg, err := s.db.Query(qAvg, argsAvg...)
	if err == nil {
		for rowsAvg.Next() {
			var hr int
			var tot int64
			if err := rowsAvg.Scan(&hr, &tot); err == nil && hr >= 0 && hr < 24 {
				hours[hr].Avg30dTokens = tot / 30
			}
		}
		rowsAvg.Close()
	}

	isToday := drillDate == todayStr
	curHour := 23
	elapsed := 24
	if isToday {
		curHour = nowLocal.Hour()
		elapsed = curHour + 1
	}

	var sum HourlySummary
	sum.ElapsedHours = elapsed
	sum.BusiestHour = -1
	for i := 0; i < 24; i++ {
		b := hours[i]
		sum.TotalDayTokens += b.Tokens
		sum.TotalDayRequests += b.Requests
		if b.Tokens > 0 {
			sum.ActiveHoursCount++
		}
		if b.Tokens > sum.BusiestTokens {
			sum.BusiestTokens = b.Tokens
			sum.BusiestHour = i
		}
		if b.Tokens > 0 && b.Tokens > b.Avg30dTokens {
			sum.Above30dAvgCount++
		}
	}
	if sum.ActiveHoursCount > 0 {
		sum.AvgPerActiveHour = sum.TotalDayTokens / int64(sum.ActiveHoursCount)
		sum.ReqPerActiveHour = sum.TotalDayRequests / int64(sum.ActiveHoursCount)
	}

	return HourlyProfile{
		TargetDate:  drillDate,
		Mode:        "day",
		IsToday:     isToday,
		CurrentHour: curHour,
		Hours:       hours,
		Summary:     sum,
	}, nil
}

func (s *Store) queryRolling24hProfile(p DashboardParams, nowLocal time.Time, loc *time.Location) (HourlyProfile, error) {
	curHourStart := time.Date(nowLocal.Year(), nowLocal.Month(), nowLocal.Day(), nowLocal.Hour(), 0, 0, 0, loc)
	windowStart := curHourStart.Add(-23 * time.Hour)
	windowEnd := curHourStart.Add(1 * time.Hour)
	avgStart := windowStart.AddDate(0, 0, -30).Unix()

	dimWhere, dimArgs := buildDimensionFilter(p)
	tzSec := int64(p.TZOffsetMin) * 60

	// Prepare 24 sequential hourly slots ending at current hour
	hours := make([]HourlyBucket, 24)
	slotByTS := make(map[int64]int, 24)
	for i := 0; i < 24; i++ {
		t := windowStart.Add(time.Duration(i) * time.Hour)
		hours[i] = HourlyBucket{
			Hour:  t.Hour(),
			Date:  t.Format("2006-01-02"),
			Label: fmt.Sprintf("%d时", t.Hour()),
		}
		slotByTS[t.Unix()] = i
	}

	whereWin := "hour_ts >= ? AND hour_ts < ?"
	argsWin := []any{windowStart.Unix(), windowEnd.Unix()}
	if dimWhere != "" {
		whereWin += " AND " + dimWhere
		argsWin = append(argsWin, dimArgs...)
	}

	qWin := fmt.Sprintf(`
		SELECT hour_ts,
		       SUM(uncached_input_tokens+cache_read_tokens+cache_write_tokens+output_tokens+reasoning_tokens) AS tot,
		       SUM(request_count) AS reqs
		FROM usage_hourly
		WHERE %s
		GROUP BY hour_ts
	`, whereWin)

	rows, err := s.db.Query(qWin, argsWin...)
	if err != nil {
		return HourlyProfile{}, err
	}
	for rows.Next() {
		var hts, tot, reqs int64
		if rows.Scan(&hts, &tot, &reqs) == nil {
			if idx, ok := slotByTS[hts]; ok {
				hours[idx].Tokens = tot
				hours[idx].Requests = reqs
			}
		}
	}
	rows.Close()

	// Trailing 30-day average per hour-of-day
	whereAvg := "hour_ts >= ? AND hour_ts < ?"
	argsAvg := []any{avgStart, windowStart.Unix()}
	if dimWhere != "" {
		whereAvg += " AND " + dimWhere
		argsAvg = append(argsAvg, dimArgs...)
	}
	avgByHr := make(map[int]int64, 24)
	qAvg := fmt.Sprintf(`
		SELECT CAST(strftime('%%H', hour_ts + %d, 'unixepoch') AS INTEGER) AS hr,
		       SUM(uncached_input_tokens+cache_read_tokens+cache_write_tokens+output_tokens+reasoning_tokens) AS tot
		FROM usage_hourly
		WHERE %s
		GROUP BY hr
	`, tzSec, whereAvg)
	rowsAvg, err := s.db.Query(qAvg, argsAvg...)
	if err == nil {
		for rowsAvg.Next() {
			var hr int
			var tot int64
			if rowsAvg.Scan(&hr, &tot) == nil && hr >= 0 && hr < 24 {
				avgByHr[hr] = tot / 30
			}
		}
		rowsAvg.Close()
	}

	var sum HourlySummary
	sum.ElapsedHours = 24
	sum.BusiestHour = -1
	for i := 0; i < 24; i++ {
		hours[i].Avg30dTokens = avgByHr[hours[i].Hour]
		b := hours[i]
		sum.TotalDayTokens += b.Tokens
		sum.TotalDayRequests += b.Requests
		if b.Tokens > 0 {
			sum.ActiveHoursCount++
		}
		if b.Tokens > sum.BusiestTokens {
			sum.BusiestTokens = b.Tokens
			sum.BusiestHour = b.Hour
			sum.BusiestDate = b.Date
		}
		if b.Tokens > 0 && b.Tokens > b.Avg30dTokens {
			sum.Above30dAvgCount++
		}
	}
	if sum.ActiveHoursCount > 0 {
		sum.AvgPerActiveHour = sum.TotalDayTokens / int64(sum.ActiveHoursCount)
		sum.ReqPerActiveHour = sum.TotalDayRequests / int64(sum.ActiveHoursCount)
	}

	return HourlyProfile{
		TargetDate:  "近 24 小时",
		Mode:        "rolling_24h",
		IsToday:     true,
		CurrentHour: 23, // rightmost bar is current hour
		Hours:       hours,
		Summary:     sum,
	}, nil
}

func (s *Store) queryTodayTotals(p DashboardParams, todayStr string, loc *time.Location) (int64, int64, error) {
	t, _ := time.ParseInLocation("2006-01-02", todayStr, loc)
	dimWhere, dimArgs := buildDimensionFilter(p)
	where := "hour_ts >= ? AND hour_ts < ?"
	args := []any{t.Unix(), t.AddDate(0, 0, 1).Unix()}
	if dimWhere != "" {
		where += " AND " + dimWhere
		args = append(args, dimArgs...)
	}
	var tok, req int64
	err := s.db.QueryRow(
		fmt.Sprintf(`SELECT COALESCE(SUM(uncached_input_tokens+cache_read_tokens+cache_write_tokens+output_tokens+reasoning_tokens), 0), COALESCE(SUM(request_count), 0) FROM usage_hourly WHERE %s`, where),
		args...,
	).Scan(&tok, &req)
	return tok, req, err
}

func (s *Store) queryTopTools(p DashboardParams, startTS, endTS int64) ([]TopToolItem, int, int, error) {
	whereParts := []string{"1=1"}
	var args []any
	if startTS > 0 {
		whereParts = append(whereParts, "hour_ts >= ?")
		args = append(args, startTS)
	}
	if endTS > 0 {
		whereParts = append(whereParts, "hour_ts < ?")
		args = append(args, endTS)
	}
	if len(p.Devices) > 0 {
		ph := make([]string, len(p.Devices))
		for i, v := range p.Devices {
			ph[i] = "?"
			args = append(args, v)
		}
		whereParts = append(whereParts, "device_id IN ("+strings.Join(ph, ",")+")")
	}
	if len(p.Harnesses) > 0 {
		ph := make([]string, len(p.Harnesses))
		for i, v := range p.Harnesses {
			ph[i] = "?"
			args = append(args, strings.ToLower(v))
		}
		whereParts = append(whereParts, "harness IN ("+strings.Join(ph, ",")+")")
	}
	if len(p.Models) > 0 {
		ph := make([]string, len(p.Models))
		for i, v := range p.Models {
			ph[i] = "?"
			args = append(args, v)
		}
		whereParts = append(whereParts, "model IN ("+strings.Join(ph, ",")+")")
	}

	w := strings.Join(whereParts, " AND ")
	rows, err := s.db.Query(
		fmt.Sprintf(`SELECT tool_name, is_mcp, harness, SUM(call_count) AS c FROM tool_hourly WHERE %s GROUP BY tool_name, is_mcp, harness ORDER BY c DESC LIMIT 30`, w),
		args...,
	)
	if err != nil {
		return nil, 0, 0, err
	}
	defer rows.Close()

	out := make([]TopToolItem, 0)
	mcpSet := make(map[string]struct{})
	allSet := make(map[string]struct{})
	for rows.Next() {
		var it TopToolItem
		var isMCP int
		if err := rows.Scan(&it.ToolName, &isMCP, &it.Harness, &it.CallCount); err == nil {
			it.IsMCP = isMCP == 1
			out = append(out, it)
			allSet[it.ToolName] = struct{}{}
			if it.IsMCP {
				mcpSet[it.ToolName] = struct{}{}
			}
		}
	}
	return out, len(mcpSet), len(allSet), nil
}

func (s *Store) queryMergedQuotas(now int64) ([]model.QuotaSnapshot, error) {
	out := make([]model.QuotaSnapshot, 0)
	seen := make(map[string]bool)

	// 1. Native CLI / rate_limit snapshots reported within last 24h
	rows, err := s.db.Query(
		`SELECT id, device_id, provider, group_label, plan_badge, short_label, short_used_pct, short_reset_at, long_label, long_used_pct, long_reset_at, source, updated_at
		 FROM quota_snapshots WHERE updated_at >= ?
		 ORDER BY provider ASC, CASE WHEN group_label = 'Gemini' THEN 0 ELSE 1 END, group_label ASC, updated_at DESC`,
		now-86400,
	)
	if err == nil {
		for rows.Next() {
			var q model.QuotaSnapshot
			if err := rows.Scan(&q.ID, &q.DeviceID, &q.Provider, &q.GroupLabel, &q.PlanBadge, &q.ShortLabel, &q.ShortUsedPct, &q.ShortResetAt, &q.LongLabel, &q.LongUsedPct, &q.LongResetAt, &q.Source, &q.UpdatedAt); err == nil {
				key := strings.ToLower(q.Provider + "|" + q.GroupLabel)
				if !seen[key] {
					seen[key] = true
					if q.GroupLabel != "" && q.GroupLabel != "默认池" && !strings.Contains(q.Provider, q.GroupLabel) {
						base := strings.TrimPrefix(q.Provider, "Google ")
						q.Provider = base + " · " + q.GroupLabel
					}
					out = append(out, q)
				}
			}
		}
		rows.Close()
	}

	// 2. User-configured Quota Rules (explicitly defined by user)
	rules, _ := s.ListQuotaRules()
	for _, r := range rules {
		if !r.Enabled {
			continue
		}
		shortTok := s.sumRollingTokens(now-int64(r.ShortWindowHours)*3600, r.HarnessFilter, r.ModelFilter)
		longTok := s.sumRollingTokens(now-int64(r.LongWindowHours)*3600, r.HarnessFilter, r.ModelFilter)
		shortPct := 0.0
		if r.ShortTokenLimit > 0 {
			shortPct = math.Min(100, math.Round(float64(shortTok)*1000/float64(r.ShortTokenLimit))/10)
		}
		longPct := 0.0
		if r.LongTokenLimit > 0 {
			longPct = math.Min(100, math.Round(float64(longTok)*1000/float64(r.LongTokenLimit))/10)
		}
		longLabel := fmt.Sprintf("%d天", r.LongWindowHours/24)
		if r.LongWindowHours < 24 {
			longLabel = fmt.Sprintf("%d小时", r.LongWindowHours)
		}
		out = append(out, model.QuotaSnapshot{
			ID:           r.ID,
			Provider:     r.Title,
			GroupLabel:   r.Title,
			PlanBadge:    r.PlanBadge,
			ShortLabel:   fmt.Sprintf("%d小时", r.ShortWindowHours),
			ShortUsedPct: shortPct,
			LongLabel:    longLabel,
			LongUsedPct:  longPct,
			Source:       "plan_rule",
			UpdatedAt:    now,
		})
	}

	return out, nil
}

func (s *Store) sumRollingTokens(sinceTS int64, harnessFilter, modelFilter string) int64 {
	where := "hour_ts >= ?"
	args := []any{sinceTS}
	if harnessFilter != "" {
		where += " AND harness = ?"
		args = append(args, strings.ToLower(harnessFilter))
	}
	if modelFilter != "" {
		where += " AND LOWER(model) LIKE ?"
		args = append(args, "%"+strings.ToLower(modelFilter)+"%")
	}
	var sum int64
	_ = s.db.QueryRow(
		fmt.Sprintf(`SELECT COALESCE(SUM(uncached_input_tokens+cache_read_tokens+cache_write_tokens+output_tokens+reasoning_tokens), 0) FROM usage_hourly WHERE %s`, where),
		args...,
	).Scan(&sum)
	return sum
}

func computeSpanDays(startStr, endStr string) int {
	st, err1 := time.Parse("2006-01-02", startStr)
	et, err2 := time.Parse("2006-01-02", endStr)
	if err1 != nil || err2 != nil || et.Before(st) {
		return 1
	}
	return int(et.Sub(st).Hours()/24) + 1
}

func buildSortedBuckets(bucketSet map[string]struct{}, gran, startStr, endStr string) []string {
	if gran == "day" && startStr != "" && endStr != "" {
		st, err1 := time.Parse("2006-01-02", startStr)
		et, err2 := time.Parse("2006-01-02", endStr)
		if err1 == nil && err2 == nil && !et.Before(st) {
			span := int(et.Sub(st).Hours()/24) + 1
			if span > 0 && span <= 400 {
				res := make([]string, 0, span)
				for d := st; !d.After(et); d = d.AddDate(0, 0, 1) {
					res = append(res, d.Format("2006-01-02"))
				}
				return res
			}
		}
	}
	res := make([]string, 0, len(bucketSet))
	for k := range bucketSet {
		res = append(res, k)
	}
	sort.Strings(res)
	return res
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
