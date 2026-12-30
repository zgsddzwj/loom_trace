import React from 'react'
import { RefreshCw, Plus, Laptop, LogOut } from 'lucide-react'
import type { DashboardData, Granularity, MetricMode, RangeMode } from '../api'

interface Props {
  metric: MetricMode
  setMetric: (m: MetricMode) => void
  granularity: Granularity
  setGranularity: (g: Granularity) => void
  range: RangeMode
  setRange: (r: RangeMode) => void
  customStart: string
  customEnd: string
  setCustomStart: (v: string) => void
  setCustomEnd: (v: string) => void
  selectedDevice: string
  setSelectedDevice: (v: string) => void
  selectedHarness: string
  setSelectedHarness: (v: string) => void
  selectedModel: string
  setSelectedModel: (v: string) => void
  data: DashboardData | null
  loading: boolean
  onRefresh: () => void
  onOpenDevices: () => void
  onLogout: () => void
}

const METRICS: Array<{ id: MetricMode; label: string }> = [
  { id: 'total', label: '总量' },
  { id: 'input', label: '输入' },
  { id: 'output', label: '输出' },
  { id: 'cache', label: '缓存命中' },
  { id: 'reasoning', label: '推理' },
  { id: 'cost', label: '等价费用' },
]

const GRANS: Array<{ id: Granularity; label: string }> = [
  { id: 'hour', label: '按时' },
  { id: 'day', label: '按日' },
  { id: 'week', label: '按周' },
  { id: 'month', label: '按月' },
]

const RANGES: Array<{ id: RangeMode; label: string }> = [
  { id: 'today', label: '今天' },
  { id: 'yesterday', label: '昨天' },
  { id: '24h', label: '近24h' },
  { id: '7d', label: '近7天' },
  { id: '30d', label: '近30天' },
  { id: '90d', label: '近90天' },
  { id: 'all', label: '全部' },
  { id: 'custom', label: '自定义' },
]

export const FilterBar: React.FC<Props> = ({
  metric, setMetric,
  granularity, setGranularity,
  range, setRange,
  customStart, customEnd, setCustomStart, setCustomEnd,
  selectedDevice, setSelectedDevice,
  selectedHarness, setSelectedHarness,
  selectedModel, setSelectedModel,
  data, loading, onRefresh, onOpenDevices, onLogout,
}) => {
  const onlineCount = data?.devices?.filter((d) => d.online).length ?? 0
  const totalDevices = data?.devices?.length ?? 0

  return (
    <div className="filter-bar">
      <div className="filter-left">
        <div className="pill-group">
          {METRICS.map((m) => (
            <button
              key={m.id}
              className={`pill-btn ${metric === m.id ? 'active' : ''}`}
              onClick={() => setMetric(m.id)}
            >
              {m.label}
            </button>
          ))}
        </div>

        <div className="pill-group">
          {GRANS.map((g) => (
            <button
              key={g.id}
              className={`pill-btn ${granularity === g.id ? 'active' : ''}`}
              onClick={() => setGranularity(g.id)}
            >
              {g.label}
            </button>
          ))}
        </div>

        <div className="pill-group">
          {RANGES.map((r) => (
            <button
              key={r.id}
              className={`pill-btn ${range === r.id ? 'active' : ''}`}
              onClick={() => setRange(r.id)}
            >
              {r.label}
            </button>
          ))}
        </div>

        {range === 'custom' && (
          <div style={{ display: 'inline-flex', alignItems: 'center', gap: 4 }}>
            <input
              type="date"
              className="select-pill"
              value={customStart}
              onChange={(e) => setCustomStart(e.target.value)}
            />
            <span style={{ color: 'var(--dim)', fontSize: 12 }}>~</span>
            <input
              type="date"
              className="select-pill"
              value={customEnd}
              onChange={(e) => setCustomEnd(e.target.value)}
            />
          </div>
        )}

        <select className="select-pill" value={selectedDevice} onChange={(e) => setSelectedDevice(e.target.value)}>
          <option value="">设备: 全部 ({totalDevices})</option>
          {data?.filter_options.devices.map((o) => (
            <option key={o.value} value={o.value}>{o.label}</option>
          ))}
        </select>

        <select className="select-pill" value={selectedHarness} onChange={(e) => setSelectedHarness(e.target.value)}>
          <option value="">Harness: 全部</option>
          {data?.filter_options.harnesses.map((o) => (
            <option key={o.value} value={o.value}>{o.label}</option>
          ))}
        </select>

        <select className="select-pill" value={selectedModel} onChange={(e) => setSelectedModel(e.target.value)}>
          <option value="">模型: 全部</option>
          {data?.filter_options.models.map((o) => (
            <option key={o.value} value={o.value}>{o.label}</option>
          ))}
        </select>
      </div>

      <div className="filter-right">
        {data && (
          <span style={{ fontSize: 12, color: 'var(--muted)' }}>
            筛选: {data.range_start} ~ {data.range_end}
          </span>
        )}
        <button className="action-btn" onClick={onOpenDevices}>
          <Laptop size={14} />
          <span>设备 {onlineCount}/{totalDevices}</span>
          <Plus size={13} />
        </button>
        <button className="action-btn" onClick={onRefresh} disabled={loading} title="刷新数据">
          <RefreshCw size={14} style={loading ? { animation: 'spin 1s linear infinite' } : undefined} />
        </button>
        <button className="action-btn" onClick={onLogout} title="退出登录" style={{ padding: '6px 8px' }}>
          <LogOut size={14} />
        </button>
      </div>
    </div>
  )
}
