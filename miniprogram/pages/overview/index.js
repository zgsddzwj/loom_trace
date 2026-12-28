const api = require('../../utils/api')
const { formatTokensShort, formatHHMM, PALETTE } = require('../../utils/format')
const { drawDualRing, drawHourlyBars } = require('../../utils/charts')

const RANGES = [
  { id: 'today', label: '今天' },
  { id: '7d', label: '7d' },
  { id: '30d', label: '30d' },
  { id: '90d', label: '90d' },
  { id: '1y', label: '一年' },
  { id: 'all', label: '全部' },
]

Page({
  data: {
    needAuth: false,
    serverUrlInput: api.getServerUrl(),
    passcodeInput: '',
    authErr: '',
    authLoading: false,

    ranges: RANGES,
    range: 'today',
    rangeLabel: '今天',
    showRemaining: false,

    deviceOptions: [{ value: '', label: '全部设备' }],
    deviceLabels: ['全部设备'],
    deviceIndex: 0,

    harnessOptions: [{ value: '', label: '全部智能体' }],
    harnessLabels: ['全部智能体'],
    harnessIndex: 0,

    todayTokensText: '0',
    heroSub: '',
    syncedTimeText: '--:--',
    quotas: [],

    kpiTotalText: '0',
    avgPerActiveHourText: '0',
    activeHoursCount: 0,
    busiestTokensText: '0',
    busiestRangeText: '-',
    busiestHourLabel: '-',
    reqTotalText: '0',
    cacheHitText: '0%',
    hourlyDayTotalText: '0',
    elapsedHours: 24,
    aboveAvgCount: 0,
  },

  onShow() {
    if (!api.getToken()) {
      this.setData({ needAuth: true, serverUrlInput: api.getServerUrl() })
    } else {
      this.loadData()
    }
  },

  onPullDownRefresh() {
    this.loadData().finally(() => wx.stopPullDownRefresh())
  },

  onServerInput(e) {
    this.setData({ serverUrlInput: e.detail.value })
  },

  onPasscodeInput(e) {
    this.setData({ passcodeInput: e.detail.value })
  },

  onSubmitAuth() {
    const code = (this.data.passcodeInput || '').trim()
    if (!code) {
      this.setData({ authErr: '请输入访问口令' })
      return
    }
    api.setServerUrl(this.data.serverUrlInput)
    this.setData({ authLoading: true, authErr: '' })
    api
      .login(code)
      .then(() => {
        this.setData({ needAuth: false, authLoading: false, passcodeInput: '' })
        this.loadData()
      })
      .catch((err) => {
        this.setData({ authLoading: false, authErr: err.message || '口令错误' })
      })
  },

  onRangeTap(e) {
    const id = e.currentTarget.dataset.id
    const found = RANGES.find((r) => r.id === id)
    this.setData({ range: id, rangeLabel: found ? found.label : id }, () => this.loadData())
  },

  onDeviceChange(e) {
    this.setData({ deviceIndex: Number(e.detail.value) || 0 }, () => this.loadData())
  },

  onHarnessChange(e) {
    this.setData({ harnessIndex: Number(e.detail.value) || 0 }, () => this.loadData())
  },

  setQuotaMode(e) {
    const rem = e.currentTarget.dataset.rem === '1'
    this.setData({ showRemaining: rem }, () => this.renderQuotas(this._rawQuotas || []))
  },

  loadData() {
    const dev = this.data.deviceOptions[this.data.deviceIndex]?.value || ''
    const harn = this.data.harnessOptions[this.data.harnessIndex]?.value || ''

    return api
      .fetchDashboard({
        range: this.data.range,
        granularity: this.data.range === 'today' ? 'hour' : 'day',
        group_by: 'model',
        devices: dev,
        harnesses: harn,
      })
      .then((res) => {
        this._rawQuotas = res.quotas || []
        const devOpts = [{ value: '', label: '全部设备' }].concat(res.filter_options?.devices || [])
        const harnOpts = [{ value: '', label: '全部智能体' }].concat(res.filter_options?.harnesses || [])

        const hp = res.hourly_profile || { hours: [], summary: {} }
        const sum = hp.summary || {}
        const bh = sum.busiest_hour >= 0 ? sum.busiest_hour : -1
        const busiestRange = bh >= 0 ? `${String(bh).padStart(2, '0')}:00-${String(bh + 1).padStart(2, '0')}:00` : '-'

        const firstQ = this._rawQuotas[0]
        const heroSub = firstQ
          ? `${firstQ.provider} · ${firstQ.long_label || '7天'}限额已用 ${Math.round(firstQ.long_used_pct)}%`
          : `已接入 ${(res.devices || []).length} 台设备 · 缓存命中 ${((res.kpis?.cache_hit_rate || 0) * 100).toFixed(1)}%`

        this.setData(
          {
            deviceOptions: devOpts,
            deviceLabels: devOpts.map((x) => x.label),
            harnessOptions: harnOpts,
            harnessLabels: harnOpts.map((x) => x.label),
            todayTokensText: formatTokensShort(res.today_tokens || 0),
            heroSub,
            syncedTimeText: formatHHMM(res.synced_at),
            kpiTotalText: formatTokensShort(res.kpis?.total_tokens || 0),
            avgPerActiveHourText: formatTokensShort(sum.avg_per_active_hour || 0),
            activeHoursCount: sum.active_hours_count || 0,
            busiestTokensText: formatTokensShort(sum.busiest_tokens || 0),
            busiestRangeText: busiestRange,
            busiestHourLabel: bh >= 0 ? `${bh}时` : '-',
            reqTotalText: String(res.kpis?.request_count || 0),
            cacheHitText: `${((res.kpis?.cache_hit_rate || 0) * 100).toFixed(1)}%`,
            hourlyDayTotalText: formatTokensShort(sum.total_day_tokens || 0),
            elapsedHours: sum.elapsed_hours || 24,
            aboveAvgCount: sum.above_30d_avg_count || 0,
          },
          () => {
            this.renderQuotas(this._rawQuotas)
            drawHourlyBars(this, '#hourlyCanvas', hp.hours || [], hp.current_hour, hp.is_today)
          }
        )
      })
      .catch((err) => {
        if (err.message === 'UNAUTHORIZED') {
          this.setData({ needAuth: true })
        } else {
          wx.showToast({ title: err.message || '加载失败', icon: 'none' })
        }
      })
  },

  renderQuotas(raw) {
    const rem = this.data.showRemaining
    const list = (raw || []).slice(0, 4).map((q, idx) => {
      const lp = rem ? Math.max(0, 100 - q.long_used_pct) : q.long_used_pct
      const sp = rem ? Math.max(0, 100 - q.short_used_pct) : q.short_used_pct
      return Object.assign({}, q, {
        id: q.id || `q_${idx}`,
        displayLongPct: Math.round(lp),
        displayShortPct: Math.round(sp),
      })
    })

    this.setData({ quotas: list }, () => {
      list.forEach((q, idx) => {
        const c1 = PALETTE[idx % PALETTE.length]
        const c2 = PALETTE[(idx + 5) % PALETTE.length]
        drawDualRing(this, `#qring-${idx}`, q.displayLongPct, q.displayShortPct, c1, c2)
      })
    })
  },
})
