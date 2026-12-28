import React, { useEffect, useRef } from 'react'
import * as echarts from 'echarts'
import type { DashboardData, GroupByMode, MetricMode } from '../api'
import { formatTokensCN, formatTokensShort, formatUSD, PALETTE } from '../utils/format'

interface Props {
  data: DashboardData
  metric: MetricMode
  groupBy: GroupByMode
  setGroupBy: (g: GroupByMode) => void
}

const GROUP_TABS: Array<{ id: GroupByMode; label: string }> = [
  { id: 'model', label: '按模型' },
  { id: 'harness', label: '按 Harness' },
  { id: 'device', label: '按设备' },
]

export const StackedTrendChart: React.FC<Props> = ({ data, metric, groupBy, setGroupBy }) => {
  const ref = useRef<HTMLDivElement>(null)

  useEffect(() => {
    if (!ref.current) return
    const chart = echarts.init(ref.current, undefined, { renderer: 'canvas' })

    const getSeriesValues = (s: DashboardData['trend_series']['series'][number]) => {
      switch (metric) {
        case 'input': return s.data_input
        case 'output': return s.data_output
        case 'cache': return s.data_cache
        case 'reasoning': return s.data_reasoning
        case 'cost': return s.data_cost
        default: return s.data_total
      }
    }

    const isCost = metric === 'cost'
    const series = data.trend_series.series.map((s, idx) => ({
      name: s.name,
      type: 'bar',
      stack: 'total',
      barMaxWidth: 28,
      emphasis: { focus: 'series' },
      itemStyle: {
        color: PALETTE[idx % PALETTE.length],
        borderRadius: idx === data.trend_series.series.length - 1 ? [3, 3, 0, 0] : [0, 0, 0, 0],
      },
      data: getSeriesValues(s),
    }))

    chart.setOption({
      backgroundColor: 'transparent',
      tooltip: {
        trigger: 'axis',
        axisPointer: { type: 'shadow' },
        backgroundColor: '#0e131f',
        borderColor: '#2a3752',
        textStyle: { color: '#e2e8f0', fontSize: 12 },
        formatter: (params: any) => {
          if (!Array.isArray(params) || !params.length) return ''
          const title = params[0].axisValue
          const nonZero = params.filter((p: any) => Number(p.value) > 0).sort((a: any, b: any) => b.value - a.value)
          const sum = nonZero.reduce((acc: number, p: any) => acc + Number(p.value), 0)
          const lines = nonZero.slice(0, 10).map((p: any) =>
            `<div style="display:flex;justify-content:space-between;gap:16px;margin-top:3px;">
              <span><span style="display:inline-block;width:8px;height:8px;border-radius:2px;background:${p.color};margin-right:6px;"></span>${p.seriesName}</span>
              <b>${isCost ? formatUSD(p.value) : formatTokensCN(p.value)}</b>
            </div>`
          )
          return `<div style="min-width:190px">
            <div style="font-weight:600;margin-bottom:5px;border-bottom:1px solid #1f2a40;padding-bottom:4px;display:flex;justify-content:space-between;">
              <span>${title}</span><span>${isCost ? formatUSD(sum) : formatTokensCN(sum)}</span>
            </div>
            ${lines.join('')}
          </div>`
        },
      },
      legend: {
        type: 'scroll',
        top: 0,
        left: 0,
        right: 10,
        textStyle: { color: '#94a3b8', fontSize: 11.5 },
        pageIconColor: '#60a5fa',
        pageTextStyle: { color: '#94a3b8' },
        itemWidth: 10,
        itemHeight: 10,
      },
      grid: { left: 56, right: 16, top: 38, bottom: 56 },
      xAxis: {
        type: 'category',
        data: data.trend_series.buckets,
        axisLine: { lineStyle: { color: '#1e273a' } },
        axisLabel: { color: '#8b99b3', fontSize: 11 },
      },
      yAxis: {
        type: 'value',
        splitLine: { lineStyle: { color: 'rgba(255,255,255,0.05)' } },
        axisLabel: {
          color: '#8b99b3',
          fontSize: 11,
          formatter: (v: number) => (isCost ? formatUSD(v) : formatTokensShort(v)),
        },
      },
      dataZoom: [
        {
          type: 'slider',
          height: 20,
          bottom: 8,
          borderColor: '#1e273a',
          backgroundColor: '#0a0e17',
          fillerColor: 'rgba(59, 130, 246, 0.18)',
          handleStyle: { color: '#3b82f6' },
          textStyle: { color: '#8b99b3', fontSize: 10 },
        },
        { type: 'inside' },
      ],
      series,
    })

    const onResize = () => chart.resize()
    window.addEventListener('resize', onResize)
    return () => {
      window.removeEventListener('resize', onResize)
      chart.dispose()
    }
  }, [data, metric])

  const groupLabel = GROUP_TABS.find((t) => t.id === groupBy)?.label || '按模型'

  return (
    <div className="card">
      <div className="card-header">
        <div>
          <div className="card-title">用量趋势（{groupLabel}堆叠）</div>
          <div className="card-subtitle">可拖动下方滑块缩放区间，支持按模型 / Harness / 设备实时切换</div>
        </div>
        <div className="pill-group">
          {GROUP_TABS.map((t) => (
            <button
              key={t.id}
              className={`pill-btn ${groupBy === t.id ? 'active' : ''}`}
              onClick={() => setGroupBy(t.id)}
            >
              {t.label}
            </button>
          ))}
        </div>
      </div>
      <div ref={ref} style={{ width: '100%', height: 320 }} />
    </div>
  )
}
