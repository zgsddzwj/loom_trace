const api = require('../../utils/api')
const { formatTokensShort, formatHHMMSS, PALETTE } = require('../../utils/format')
const { drawDualRing, drawHourlyBars, drawDailyBars } = require('../../utils/charts')

const RANGES = [
  { id: 'today', label: '今天' },
  { id: 'yesterday', label: '昨天' },
  { id: '24h', label: '24h' },
  { id: '7d', label: '7d' },
  { id: '30d', label: '30d' },
  { id: 'all', label: '全部' },
]

function formatDateLocal(d) {
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`
}

function getTodayDateStr() {
  return formatDateLocal(new Date())
}

function shiftDateStr(dateStr, delta) {
  const parts = (dateStr || getTodayDateStr()).split('-').map(Number)
  const d = new Date(parts[0], parts[1] - 1, parts[2])
  d.setDate(d.getDate() + delta)
  return formatDateLocal(d)
}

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
    todayDate: getTodayDateStr(),
    selectedDate: getTodayDateStr(),
    hourlyTargetDate: getTodayDateStr(),
    hourlyDateValue: getTodayDateStr(),
    canStepNext: false,
    showRemaining: false,

    deviceOptions: [{ value: '', label: '全部设备' }],
    deviceLabels: ['全部设备'],
    deviceIndex: 0,

    harnessOptions: [{ value: '', label: '全部智能体' }],
    harnessLabels: ['全部智能体'],
    harnessIndex: 0,

    todayTokensText: '0',
    heroSub: '',
    syncedTimeText: '--:--:--',
    refreshing: false,
    quotas: [],

    kpiTotalText: '0',
    eff2ValText: '0',
    eff2SubText: '每个活跃小时 · 0 个活跃小时',
    eff3ValText: '0',
    eff3SubText: '用量最多的一小时 · -',
    chartMode: 'hourly',
    chartTitle: '每小时用量',
    chartLegendText: '',
    chartAvgLegend: '日均',
    dailyPeakLabel: '-',
    dailyPeakTokensText: '0',
    dailySpanText: '',
    dailyAvgText: '',
    hourlyBusiestHourLabel: '-',
    hourlyBusiestTokensText: '0',
    hourlyActiveHoursCount: 0,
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
    this.loadData({ showFeedback: true }).finally(() => wx.stopPullDownRefresh())
  },

  onRefreshTap() {
    if (this.data.refreshing) return
    try {
      if (wx.vibrateShort) wx.vibrateShort({ type: 'light' })
    } catch (_) {}
    this.loadData({ showFeedback: true })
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
    const today = getTodayDateStr()
    let selDate = today
    if (id === 'yesterday') selDate = shiftDateStr(today, -1)
    this.setData(
      { range: id, rangeLabel: found ? found.label : id, todayDate: today, selectedDate: selDate },
      () => this.loadData()
    )
  },

  onDatePick(e) {
    const picked = e.detail.value
    if (!picked) return
    const today = getTodayDateStr()
    const yesterday = shiftDateStr(today, -1)
    if (picked === today) {
      this.setData({ range: 'today', rangeLabel: '今天', selectedDate: today }, () => this.loadData())
    } else if (picked === yesterday) {
      this.setData({ range: 'yesterday', rangeLabel: '昨天', selectedDate: yesterday }, () => this.loadData())
    } else {
      this.setData({ range: 'custom', rangeLabel: picked, selectedDate: picked }, () => this.loadData())
    }
  },

  onStepDay(e) {
    const delta = Number(e.currentTarget.dataset.delta) || 0
    const cur = this.data.hourlyDateValue || getTodayDateStr()
    const next = shiftDateStr(cur, delta)
    const today = getTodayDateStr()
    if (next > today) return
    const yesterday = shiftDateStr(today, -1)
    if (next === today) {
      this.setData({ range: 'today', rangeLabel: '今天', selectedDate: today }, () => this.loadData())
    } else if (next === yesterday) {
      this.setData({ range: 'yesterday', rangeLabel: '昨天', selectedDate: yesterday }, () => this.loadData())
    } else {
      this.setData({ range: 'custom', rangeLabel: next, selectedDate: next }, () => this.loadData())
    }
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

  loadData(opts = {}) {
    const dev = this.data.deviceOptions[this.data.deviceIndex]?.value || ''
    const harn = this.data.harnessOptions[this.data.harnessIndex]?.value || ''
    const startedAt = Date.now()
    const showFeedback = !!(opts && opts.showFeedback)

    this.setData({ refreshing: true })

    const finishSpin = (cb) => {
      const elapsed = Date.now() - startedAt
      const wait = Math.max(0, 550 - elapsed)
      setTimeout(() => {
        this.setData({ refreshing: false }, cb)
      }, wait)
    }

    const isHourlyMode =
      this.data.range === 'today' ||
      this.data.range === 'yesterday' ||
      this.data.range === '24h' ||
      this.data.range === 'custom'
    const reqGran = isHourlyMode ? 'hour' : this.data.range === 'all' ? 'month' : 'day'

    const reqParams = {
      range: this.data.range,
      granularity: reqGran,
      group_by: 'model',
      devices: dev,
      harnesses: harn,
    }
    if (this.data.range === 'custom' && this.data.selectedDate) {
      reqParams.start = this.data.selectedDate
      reqParams.end = this.data.selectedDate
      reqParams.drill_date = this.data.selectedDate
    }

    return api
      .fetchDashboard(reqParams)
      .then((res) => {
        this._rawQuotas = res.quotas || []
        const devOpts = [{ value: '', label: '全部设备' }].concat(res.filter_options?.devices || [])
        const harnOpts = [{ value: '', label: '全部智能体' }].concat(res.filter_options?.harnesses || [])

        const hp = res.hourly_profile || { hours: [], summary: {} }
        const sum = hp.summary || {}
        const kpis = res.kpis || {}
        const today = getTodayDateStr()

        const bh = sum.busiest_hour >= 0 ? sum.busiest_hour : -1
        const hourlyRangeStr = bh >= 0 ? `${String(bh).padStart(2, '0')}:00-${String((bh + 1) % 24).padStart(2, '0')}:00` : '-'

        const targetDate = hp.target_date || today
        const dateVal = /^\d{4}-\d{2}-\d{2}$/.test(targetDate) ? targetDate : today

        const chartMode = isHourlyMode ? 'hourly' : this.data.range === 'all' ? 'monthly' : 'daily'
        const chartTitle = chartMode === 'hourly' ? '每小时用量' : chartMode === 'monthly' ? '每月用量' : '每日用量'

        // Build daily/monthly series from trend_series buckets
        let barItems = []
        let avgBarVal = 0
        let dailyPeakLabel = '-'
        let dailyPeakTokens = 0
        let activeBuckets = 0
        if (!isHourlyMode) {
          const ts = res.trend_series || { buckets: [], series: [] }
          const buckets = ts.buckets || []
          const series = ts.series || []
          barItems = buckets.map((bk, idx) => {
            let tot = 0
            for (let s = 0; s < series.length; s++) {
              tot += (series[s].data_total && series[s].data_total[idx]) || 0
            }
            if (tot > 0) activeBuckets++
            const shortLbl = bk.length === 10 ? bk.slice(5) : bk // "2026-12-29" -> "12-29", "2026-12" -> "2026-12"
            if (tot > dailyPeakTokens) {
              dailyPeakTokens = tot
              dailyPeakLabel = shortLbl
            }
            return { label: shortLbl, fullDate: bk, tokens: tot }
          })
          avgBarVal = buckets.length > 0 ? Math.round((kpis.total_tokens || 0) / buckets.length) : 0
        }

        // Adapt 2x2 Efficiency Card metrics cleanly to hourly vs multi-day mode
        let eff2ValText = formatTokensShort(sum.avg_per_active_hour || 0)
        let eff2SubText = `每个活跃小时 · ${sum.active_hours_count || 0} 个活跃小时`
        let eff3ValText = formatTokensShort(sum.busiest_tokens || 0)
        let eff3SubText = `用量最多的一小时 · ${hourlyRangeStr}`

        if (!isHourlyMode) {
          eff2ValText = formatTokensShort(kpis.daily_avg_tokens || 0)
          eff2SubText = `日均用量 · ${kpis.active_days || 0}/${kpis.span_days || 0} 天活跃`
          eff3ValText = formatTokensShort(kpis.peak_day?.tokens || dailyPeakTokens)
          eff3SubText = `单日峰值 · ${kpis.peak_day?.date || dailyPeakLabel}`
        }

        const chartLegendText =
          chartMode === 'monthly'
            ? `近 ${barItems.length} 个月 共 ${formatTokensShort(kpis.total_tokens || 0)}`
            : `近 ${barItems.length} 天 共 ${formatTokensShort(kpis.total_tokens || 0)}`
        const chartAvgLegend = chartMode === 'monthly' ? `月均 ${formatTokensShort(avgBarVal)}` : `日均 ${formatTokensShort(avgBarVal)}`
        const dailySpanText =
          chartMode === 'monthly'
            ? `共 ${kpis.active_days || 0} 天有用量`
            : `${barItems.length} 天中有 ${activeBuckets} 天有用量`
        const dailyAvgText =
          chartMode === 'monthly'
            ? `日均 ${formatTokensShort(kpis.daily_avg_tokens || 0)}`
            : `日均 ${formatTokensShort(avgBarVal)}`

        const firstQ = this._rawQuotas[0]
        const heroSub = firstQ
          ? `${firstQ.provider} · ${firstQ.long_label || '7天'}限额已用 ${Math.round(firstQ.long_used_pct)}%`
          : `已接入 ${(res.devices || []).length} 台设备 · 缓存命中 ${((kpis.cache_hit_rate || 0) * 100).toFixed(1)}%`

        this.setData(
          {
            todayDate: today,
            hourlyTargetDate: targetDate,
            hourlyDateValue: dateVal,
            canStepNext: dateVal < today,
            chartMode,
            chartTitle,
            chartLegendText,
            chartAvgLegend,
            dailyPeakLabel,
            dailyPeakTokensText: formatTokensShort(dailyPeakTokens),
            dailySpanText,
            dailyAvgText,
            deviceOptions: devOpts,
            deviceLabels: devOpts.map((x) => x.label),
            harnessOptions: harnOpts,
            harnessLabels: harnOpts.map((x) => x.label),
            todayTokensText: formatTokensShort(res.today_tokens || 0),
            heroSub,
            syncedTimeText: formatHHMMSS(res.synced_at),
            kpiTotalText: formatTokensShort(kpis.total_tokens || 0),
            eff2ValText,
            eff2SubText,
            eff3ValText,
            eff3SubText,
            hourlyBusiestHourLabel: bh >= 0 ? `${bh}时` : '-',
            hourlyBusiestTokensText: formatTokensShort(sum.busiest_tokens || 0),
            hourlyActiveHoursCount: sum.active_hours_count || 0,
            reqTotalText: String(kpis.request_count || 0),
            cacheHitText: `${((kpis.cache_hit_rate || 0) * 100).toFixed(1)}%`,
            hourlyDayTotalText: formatTokensShort(sum.total_day_tokens || 0),
            elapsedHours: sum.elapsed_hours || 24,
            aboveAvgCount: sum.above_30d_avg_count || 0,
          },
          () => {
            this.renderQuotas(this._rawQuotas)
            if (isHourlyMode) {
              drawHourlyBars(this, '#hourlyCanvas', hp.hours || [], hp.current_hour, hp.is_today)
            } else {
              drawDailyBars(this, '#hourlyCanvas', barItems, avgBarVal)
            }
          }
        )
        finishSpin(() => {
          if (showFeedback) {
            wx.showToast({ title: '已刷新', icon: 'success', duration: 900 })
          }
        })
      })
      .catch((err) => {
        finishSpin(() => {
          if (err.message === 'UNAUTHORIZED') {
            this.setData({ needAuth: true })
          } else {
            wx.showToast({ title: err.message || '加载失败', icon: 'none' })
          }
        })
      })
  },

  renderQuotas(raw) {
    const rem = this.data.showRemaining
    const list = (raw || []).slice(0, 4).map((q, idx) => {
      const lp = rem ? Math.max(0, 100 - q.long_used_pct) : q.long_used_pct
      const sp = rem ? Math.max(0, 100 - q.short_used_pct) : q.short_used_pct
      const hasGroup = q.group_label && q.group_label !== '默认池'
      let title = (q.provider || '').replace(/^Google\s+/i, '')
      let subTitle = ''
      if (hasGroup) {
        const suffix = ` · ${q.group_label}`
        if (title.endsWith(suffix)) {
          title = title.slice(0, -suffix.length)
        }
        subTitle = q.group_label
      }
      return Object.assign({}, q, {
        id: q.id || `q_${idx}`,
        title,
        subTitle,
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
