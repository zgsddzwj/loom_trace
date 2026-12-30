const api = require('../../utils/api')
const { formatTokensShort, PALETTE } = require('../../utils/format')
const { drawDonut, drawMiniHeatmap } = require('../../utils/charts')

function getTodayStr() {
  const d = new Date()
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`
}

Page({
  data: {
    groupBy: 'model',
    range: '30d',
    todayDate: getTodayStr(),
    selectedDate: getTodayStr(),
    inputText: '0',
    outputText: '0',
    cacheHitText: '0%',
    mcpCalls: 0,
    toolCalls: 0,
    costText: '$0.00',
    breakdown: [],
  },

  onShow() {
    if (api.getToken()) {
      this.loadData()
    }
  },

  onPullDownRefresh() {
    this.loadData().finally(() => wx.stopPullDownRefresh())
  },

  setGroupBy(e) {
    this.setData({ groupBy: e.currentTarget.dataset.g }, () => this.loadData())
  },

  setRange(e) {
    this.setData({ range: e.currentTarget.dataset.r, todayDate: getTodayStr() }, () => this.loadData())
  },

  onDatePick(e) {
    const picked = e.detail.value
    if (!picked) return
    this.setData({ range: 'custom', selectedDate: picked }, () => this.loadData())
  },

  loadData() {
    const params = {
      range: this.data.range,
      granularity:
        this.data.range === 'today' || this.data.range === 'yesterday' || this.data.range === '24h' || this.data.range === 'custom'
          ? 'hour'
          : 'day',
      group_by: this.data.groupBy,
    }
    if (this.data.range === 'custom' && this.data.selectedDate) {
      params.start = this.data.selectedDate
      params.end = this.data.selectedDate
    }
    return api
      .fetchDashboard(params)
      .then((res) => {
        const kpis = res.kpis || {}
        const list = (res.breakdown || []).slice(0, 12).map((b, idx) =>
          Object.assign({}, b, {
            color: PALETTE[idx % PALETTE.length],
            totalText: formatTokensShort(b.total_tokens),
            cachePct: ((b.cache_hit_rate || 0) * 100).toFixed(1),
          })
        )
        this.setData(
          {
            inputText: formatTokensShort(kpis.input_tokens || 0),
            outputText: formatTokensShort(kpis.output_tokens || 0),
            cacheHitText: `${((kpis.cache_hit_rate || 0) * 100).toFixed(1)}%`,
            mcpCalls: kpis.mcp_calls || 0,
            toolCalls: kpis.tool_calls || 0,
            costText: `$${(kpis.est_cost_usd || 0).toFixed(2)}`,
            breakdown: list,
          },
          () => {
            drawDonut(this, '#donutCanvas', list, formatTokensShort(kpis.total_tokens || 0))
            drawMiniHeatmap(this, '#heatmapCanvas', res.calendar_heatmap || [])
          }
        )
      })
      .catch((err) => {
        wx.showToast({ title: err.message || '加载失败', icon: 'none' })
      })
  },
})
