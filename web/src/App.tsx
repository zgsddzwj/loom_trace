import React, { useCallback, useEffect, useState } from 'react'
import {
  fetchDashboard,
  getStoredToken,
  loginWithPasscode,
  setStoredToken,
  type DashboardData,
  type Granularity,
  type GroupByMode,
  type MetricMode,
  type RangeMode,
} from './api'
import { LoginGate } from './components/LoginGate'
import { FilterBar } from './components/FilterBar'
import { KpiRow } from './components/KpiRow'
import { StackedTrendChart } from './components/StackedTrendChart'
import { ShareDonutChart } from './components/ShareDonutChart'
import { CalendarHeatmap } from './components/CalendarHeatmap'
import { IoCacheDualChart } from './components/IoCacheDualChart'
import { HourlyActivityCard } from './components/HourlyActivityCard'
import { QuotaRingsPanel } from './components/QuotaRingsPanel'
import { DeviceModal } from './components/DeviceModal'
import { formatPct, formatTokensCN, formatUSD } from './utils/format'

export const App: React.FC = () => {
  const [authed, setAuthed] = useState<boolean>(!!getStoredToken())
  const [bootstrapping, setBootstrapping] = useState(true)

  const [metric, setMetric] = useState<MetricMode>('total')
  const [granularity, setGranularity] = useState<Granularity>('day')
  const [range, setRange] = useState<RangeMode>('all')
  const [customStart, setCustomStart] = useState('')
  const [customEnd, setCustomEnd] = useState('')
  const [groupBy, setGroupBy] = useState<GroupByMode>('model')
  const [selectedDevice, setSelectedDevice] = useState('')
  const [selectedHarness, setSelectedHarness] = useState('')
  const [selectedModel, setSelectedModel] = useState('')
  const [drillDate, setDrillDate] = useState('')

  const [data, setData] = useState<DashboardData | null>(null)
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')
  const [showDevices, setShowDevices] = useState(false)

  // Support magic URL `?key=PASSCODE` for one-click passwordless bookmark login
  useEffect(() => {
    const sp = new URLSearchParams(window.location.search)
    const key = sp.get('key')
    if (key) {
      loginWithPasscode(key)
        .then(() => {
          setAuthed(true)
          sp.delete('key')
          const clean = sp.toString()
          window.history.replaceState({}, '', `${window.location.pathname}${clean ? '?' + clean : ''}`)
        })
        .catch(() => {})
        .finally(() => setBootstrapping(false))
    } else {
      setBootstrapping(false)
    }
  }, [])

  const load = useCallback(async (silent = false) => {
    if (!authed) return
    if (!silent) {
      setLoading(true)
      setError('')
    }
    try {
      const resp = await fetchDashboard({
        range,
        start: customStart,
        end: customEnd,
        granularity,
        group_by: groupBy,
        devices: selectedDevice ? [selectedDevice] : undefined,
        harnesses: selectedHarness ? [selectedHarness] : undefined,
        models: selectedModel ? [selectedModel] : undefined,
        drill_date: drillDate || undefined,
      })
      setData(resp)
      setError('')
    } catch (err: any) {
      if (err.message === 'UNAUTHORIZED') {
        setAuthed(false)
      } else if (!silent) {
        setError(err.message || '加载失败')
      }
    } finally {
      if (!silent) setLoading(false)
    }
  }, [authed, range, customStart, customEnd, granularity, groupBy, selectedDevice, selectedHarness, selectedModel, drillDate])

  useEffect(() => {
    load(false)
  }, [load])

  // Silent live auto-refresh every 30s while tab is visible, plus instant refresh on tab return
  useEffect(() => {
    if (!authed) return
    const timer = window.setInterval(() => {
      if (document.visibilityState === 'visible') {
        load(true)
      }
    }, 30000)
    const onVisible = () => {
      if (document.visibilityState === 'visible') {
        load(true)
      }
    }
    document.addEventListener('visibilitychange', onVisible)
    return () => {
      window.clearInterval(timer)
      document.removeEventListener('visibilitychange', onVisible)
    }
  }, [authed, load])

  const handleRangeChange = (r: RangeMode) => {
    setRange(r)
    setDrillDate('')
    if (r === 'today' || r === 'yesterday' || r === '24h') setGranularity('hour')
    else if (granularity === 'hour') setGranularity('day')
  }

  const handleViewFullDay = (date: string) => {
    setRange('custom')
    setCustomStart(date)
    setCustomEnd(date)
    setGranularity('hour')
    setDrillDate(date)
  }

  const handlePickSlice = useCallback(
    (key: string) => {
      if (groupBy === 'model') setSelectedModel((prev) => (prev === key ? '' : key))
      else if (groupBy === 'harness') setSelectedHarness((prev) => (prev === key ? '' : key))
      else if (groupBy === 'device') setSelectedDevice((prev) => (prev === key ? '' : key))
    },
    [groupBy]
  )

  if (bootstrapping) {
    return <div style={{ padding: 40, textAlign: 'center', color: 'var(--muted)' }}>LoomTrace 正在加载...</div>
  }

  if (!authed) {
    return <LoginGate onSuccess={() => setAuthed(true)} />
  }

  const selectedHarnessLabel =
    selectedHarness
      ? data?.filter_options.harnesses.find((h) => h.value === selectedHarness)?.label || selectedHarness
      : '全部智能体'

  return (
    <div className="app-shell">
      <FilterBar
        metric={metric}
        setMetric={setMetric}
        granularity={granularity}
        setGranularity={setGranularity}
        range={range}
        setRange={handleRangeChange}
        customStart={customStart}
        customEnd={customEnd}
        setCustomStart={setCustomStart}
        setCustomEnd={setCustomEnd}
        selectedDevice={selectedDevice}
        setSelectedDevice={setSelectedDevice}
        selectedHarness={selectedHarness}
        setSelectedHarness={setSelectedHarness}
        selectedModel={selectedModel}
        setSelectedModel={setSelectedModel}
        data={data}
        loading={loading}
        onRefresh={() => load(false)}
        onOpenDevices={() => setShowDevices(true)}
        onLogout={() => {
          setStoredToken('')
          setAuthed(false)
        }}
      />

      {error && (
        <div className="card" style={{ borderColor: '#ef4444', color: '#fca5a5', marginBottom: 14 }}>
          数据加载异常：{error}
        </div>
      )}

      {data && (
        <>
          <KpiRow data={data} metric={metric} />

          <div className="row-trend">
            <StackedTrendChart data={data} metric={metric} groupBy={groupBy} setGroupBy={setGroupBy} />
            <ShareDonutChart data={data} metric={metric} groupBy={groupBy} onPickSlice={handlePickSlice} />
          </div>

          <div className="row-two">
            <CalendarHeatmap
              data={data}
              drillDate={data.hourly_profile.target_date}
              onSelectDate={(d) => setDrillDate(d)}
            />
            <IoCacheDualChart data={data} />
          </div>

          <div className="row-two">
            <HourlyActivityCard
              data={data}
              selectedHarnessLabel={selectedHarnessLabel}
              onSelectDate={(d) => setDrillDate(d)}
              onViewFullDay={handleViewFullDay}
              onResetToday={() => {
                setDrillDate('')
                if (range === 'yesterday' || range === '24h' || (range === 'custom' && customStart === customEnd)) {
                  setRange('today')
                }
              }}
            />
            <QuotaRingsPanel data={data} onChanged={() => load(false)} />
          </div>

          {/* Detail breakdown table */}
          <div className="card">
            <div className="card-header">
              <div>
                <div className="card-title">
                  明细排行榜（按{groupBy === 'harness' ? ' Harness ' : groupBy === 'device' ? '设备' : '模型'}）
                </div>
                <div className="card-subtitle">展示当前筛选条件下的精确消耗、缓存命中率、请求数与 API 等价成本</div>
              </div>
            </div>
            <div style={{ overflowX: 'auto' }}>
              <table style={{ width: '100%', borderCollapse: 'collapse', fontSize: 13 }}>
                <thead>
                  <tr style={{ color: 'var(--muted)', borderBottom: '1px solid var(--border)', textAlign: 'left' }}>
                    <th style={{ padding: '8px 10px' }}>名称</th>
                    <th style={{ padding: '8px 10px' }}>总 Tokens</th>
                    <th style={{ padding: '8px 10px' }}>占比</th>
                    <th style={{ padding: '8px 10px' }}>输入</th>
                    <th style={{ padding: '8px 10px' }}>输出</th>
                    <th style={{ padding: '8px 10px' }}>缓存命中率</th>
                    <th style={{ padding: '8px 10px' }}>请求数</th>
                    <th style={{ padding: '8px 10px' }}>MCP / 工具</th>
                    <th style={{ padding: '8px 10px' }}>等价费用</th>
                  </tr>
                </thead>
                <tbody>
                  {data.breakdown.slice(0, 20).map((b) => (
                    <tr key={b.key} style={{ borderBottom: '1px solid rgba(255,255,255,0.04)' }}>
                      <td style={{ padding: '9px 10px', fontWeight: 600 }}>{b.label}</td>
                      <td style={{ padding: '9px 10px' }}>{formatTokensCN(b.total_tokens)}</td>
                      <td style={{ padding: '9px 10px', color: '#60a5fa' }}>{b.share_pct.toFixed(2)}%</td>
                      <td style={{ padding: '9px 10px' }}>{formatTokensCN(b.input_tokens)}</td>
                      <td style={{ padding: '9px 10px' }}>{formatTokensCN(b.output_tokens)}</td>
                      <td style={{ padding: '9px 10px', color: '#a78bfa' }}>{formatPct(b.cache_hit_rate)}</td>
                      <td style={{ padding: '9px 10px' }}>{b.request_count.toLocaleString('zh-CN')}</td>
                      <td style={{ padding: '9px 10px', color: 'var(--muted)' }}>
                        {b.mcp_calls.toLocaleString()} / {b.tool_calls.toLocaleString()}
                      </td>
                      <td style={{ padding: '9px 10px', color: '#34d399' }}>{formatUSD(b.cost_usd)}</td>
                    </tr>
                  ))}
                  {data.breakdown.length === 0 && (
                    <tr>
                      <td colSpan={9} style={{ padding: 28, textAlign: 'center', color: 'var(--dim)' }}>
                        当前筛选区间暂无数据
                      </td>
                    </tr>
                  )}
                </tbody>
              </table>
            </div>
          </div>
        </>
      )}

      {showDevices && (
        <DeviceModal
          devices={data?.devices || []}
          onClose={() => setShowDevices(false)}
          onChanged={() => load(false)}
        />
      )}
    </div>
  )
}
export default App
