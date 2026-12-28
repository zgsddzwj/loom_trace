import React from 'react'
import { Database, ArrowDownToLine, ArrowUpFromLine, Zap, Calendar, Flame, Wrench } from 'lucide-react'
import type { DashboardData, MetricMode } from '../api'
import { formatPct, formatTokensCN, formatUSD } from '../utils/format'

interface Props {
  data: DashboardData
  metric: MetricMode
}

export const KpiRow: React.FC<Props> = ({ data, metric }) => {
  const { kpis } = data
  const inRatio = kpis.total_tokens > 0 ? kpis.input_tokens / kpis.total_tokens : 0
  const outRatio = kpis.total_tokens > 0 ? kpis.output_tokens / kpis.total_tokens : 0
  const activeRatio = kpis.span_days > 0 ? Math.min(1, kpis.active_days / kpis.span_days) : 0
  const useMCPPrimary = kpis.mcp_calls > 0

  return (
    <div className="kpi-grid">
      <div className={`kpi-card ${metric === 'total' || metric === 'cost' ? 'highlight' : ''}`}>
        <div className="kpi-head">
          <span className="kpi-icon"><Database size={14} /></span>
          <span>{metric === 'cost' ? 'API 等价费用' : '总 tokens'}</span>
        </div>
        <div className="kpi-value">
          {metric === 'cost' ? formatUSD(kpis.est_cost_usd) : formatTokensCN(kpis.total_tokens)}
        </div>
        <div className="kpi-sub">
          {metric === 'cost'
            ? `总用量 ${formatTokensCN(kpis.total_tokens)} · ${kpis.request_count.toLocaleString()} 次请求`
            : `日均 ${formatTokensCN(kpis.daily_avg_tokens)} · 区间 ${kpis.span_days} 天`}
        </div>
      </div>

      <div className={`kpi-card ${metric === 'input' ? 'highlight' : ''}`}>
        <div className="kpi-head">
          <span className="kpi-icon" style={{ background: 'rgba(6, 182, 212, 0.14)', color: '#22d3ee' }}>
            <ArrowDownToLine size={14} />
          </span>
          <span>输入 tokens</span>
        </div>
        <div className="kpi-value">{formatTokensCN(kpis.input_tokens)}</div>
        <div className="kpi-sub">{formatPct(inRatio)} 占比 · 净输入 {formatTokensCN(kpis.uncached_input_tokens)}</div>
      </div>

      <div className={`kpi-card ${metric === 'output' || metric === 'reasoning' ? 'highlight' : ''}`}>
        <div className="kpi-head">
          <span className="kpi-icon" style={{ background: 'rgba(16, 185, 129, 0.14)', color: '#34d399' }}>
            <ArrowUpFromLine size={14} />
          </span>
          <span>{metric === 'reasoning' ? '推理 tokens' : '输出 tokens'}</span>
        </div>
        <div className="kpi-value">
          {metric === 'reasoning' ? formatTokensCN(kpis.reasoning_tokens) : formatTokensCN(kpis.output_tokens)}
        </div>
        <div className="kpi-sub">
          {formatPct(outRatio)} 占比 · 含推理 {formatTokensCN(kpis.reasoning_tokens)}
        </div>
      </div>

      <div className={`kpi-card ${metric === 'cache' ? 'highlight' : ''}`}>
        <div className="kpi-head">
          <span className="kpi-icon" style={{ background: 'rgba(139, 92, 246, 0.16)', color: '#a78bfa' }}>
            <Zap size={14} />
          </span>
          <span>缓存命中率</span>
        </div>
        <div className="kpi-value">{formatPct(kpis.cache_hit_rate)}</div>
        <div className="kpi-sub">命中 {formatTokensCN(kpis.cache_read_tokens)}</div>
      </div>

      <div className="kpi-card">
        <div className="kpi-head">
          <span className="kpi-icon" style={{ background: 'rgba(245, 158, 11, 0.15)', color: '#fbbf24' }}>
            <Calendar size={14} />
          </span>
          <span>有用量天数</span>
        </div>
        <div className="kpi-value">{kpis.active_days}</div>
        <div className="kpi-sub">区间 {kpis.span_days} 天 · 活跃率 {Math.round(activeRatio * 100)}%</div>
      </div>

      <div className="kpi-card">
        <div className="kpi-head">
          <span className="kpi-icon" style={{ background: 'rgba(236, 72, 153, 0.15)', color: '#f472b6' }}>
            <Flame size={14} />
          </span>
          <span>单日峰值</span>
        </div>
        <div className="kpi-value">{formatTokensCN(kpis.peak_day.tokens)}</div>
        <div className="kpi-sub">{kpis.peak_day.date || '-'} · 估值 {formatUSD(kpis.est_cost_usd)}</div>
      </div>

      <div className="kpi-card">
        <div className="kpi-head">
          <span className="kpi-icon" style={{ background: 'rgba(34, 197, 94, 0.15)', color: '#4ade80' }}>
            <Wrench size={14} />
          </span>
          <span>{useMCPPrimary ? 'MCP 调用' : '工具调用'}</span>
        </div>
        <div className="kpi-value">
          {(useMCPPrimary ? kpis.mcp_calls : kpis.tool_calls).toLocaleString('zh-CN')}
        </div>
        <div className="kpi-sub">
          {useMCPPrimary
            ? `${kpis.distinct_mcp_tools} 个 MCP · 全部工具 ${kpis.tool_calls.toLocaleString()}`
            : `${kpis.distinct_tools} 个工具 · ${kpis.request_count.toLocaleString()} 次请求`}
        </div>
      </div>
    </div>
  )
}
