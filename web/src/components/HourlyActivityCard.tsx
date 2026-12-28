import React, { useEffect, useRef } from 'react'
import * as echarts from 'echarts'
import type { DashboardData } from '../api'
import { formatTokensCN, formatTokensShort } from '../utils/format'

interface Props {
  data: DashboardData
  selectedHarnessLabel: string
  onResetToday: () => void
}

export const HourlyActivityCard: React.FC<Props> = ({ data, selectedHarnessLabel, onResetToday }) => {
  const ref = useRef<HTMLDivElement>(null)
  const hp = data.hourly_profile
  const sum = hp.summary

  useEffect(() => {
    if (!ref.current) return
    const chart = echarts.init(ref.current, undefined, { renderer: 'canvas' })
    const labels = hp.hours.map((h) => `${h.hour}时`)
    const vals = hp.hours.map((h) => h.tokens)
    const avgVals = hp.hours.map((h) => h.avg_30d_tokens)
    const peakHour = sum.busiest_hour

    const markLines: any[] = []
    if (hp.is_today && hp.current_hour >= 0 && hp.current_hour < 24) {
      markLines.push({
        xAxis: hp.current_hour,
        lineStyle: { color: '#64748b', type: 'dashed', width: 1.2 },
        label: {
          formatter: '现在',
          color: '#94a3b8',
          fontSize: 11,
          position: 'insideEndTop',
        },
      })
    }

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
          const idx = params[0].dataIndex
          const h = hp.hours[idx]
          return `<div>
            <div style="font-weight:600;margin-bottom:4px;">${hp.target_date} ${String(h.hour).padStart(2, '0')}:00 - ${String(h.hour + 1).padStart(2, '0')}:00</div>
            <div>当日用量: <b style="color:#f472b6">${formatTokensCN(h.tokens)}</b> (${h.requests} 次请求)</div>
            <div>30 天平均: <b>${formatTokensCN(h.avg_30d_tokens)}</b></div>
          </div>`
        },
      },
      grid: { left: 52, right: 16, top: 28, bottom: 26 },
      xAxis: {
        type: 'category',
        data: labels,
        axisLine: { lineStyle: { color: '#1e273a' } },
        axisTick: { show: false },
        axisLabel: {
          color: '#8b99b3',
          fontSize: 11,
          interval: 2,
        },
      },
      yAxis: {
        type: 'value',
        splitLine: { lineStyle: { color: 'rgba(255,255,255,0.06)' } },
        axisLabel: {
          color: '#8b99b3',
          fontSize: 11,
          formatter: (v: number) => formatTokensShort(v),
        },
      },
      series: [
        {
          name: selectedHarnessLabel,
          type: 'bar',
          barWidth: '64%',
          data: vals.map((v, idx) => ({
            value: v,
            label: idx === peakHour && v > 0
              ? {
                  show: true,
                  position: 'top',
                  formatter: formatTokensShort(v),
                  color: '#f8fafc',
                  fontSize: 11.5,
                  fontWeight: 600,
                }
              : { show: false },
          })),
          itemStyle: {
            color: new echarts.graphic.LinearGradient(0, 0, 0, 1, [
              { offset: 0, color: '#f43f8e' },
              { offset: 1, color: '#db2777' },
            ]),
            borderRadius: [4, 4, 0, 0],
          },
          markLine: markLines.length ? { symbol: 'none', silent: true, data: markLines } : undefined,
        },
        {
          name: '30 天平均',
          type: 'scatter',
          symbol: 'rect',
          symbolSize: [14, 2.5],
          itemStyle: { color: 'rgba(226, 232, 240, 0.72)' },
          data: avgVals,
          z: 5,
        },
      ],
    })

    const onResize = () => chart.resize()
    window.addEventListener('resize', onResize)
    return () => {
      window.removeEventListener('resize', onResize)
      chart.dispose()
    }
  }, [hp, sum, selectedHarnessLabel])

  return (
    <div className="card">
      <div className="card-header">
        <div>
          <div className="card-title">每小时用量（{hp.target_date}）</div>
          <div className="card-subtitle" style={{ display: 'flex', alignItems: 'center', gap: 12 }}>
            <span>
              <span style={{ display: 'inline-block', width: 8, height: 8, borderRadius: '50%', background: '#ec4899', marginRight: 5 }} />
              {selectedHarnessLabel} {formatTokensShort(sum.total_day_tokens)}
            </span>
            <span>
              <span style={{ display: 'inline-block', width: 10, height: 2, background: '#cbd5e1', verticalAlign: 'middle', marginRight: 5 }} />
              30 天平均
            </span>
          </div>
        </div>
        {!hp.is_today && (
          <button className="action-btn" onClick={onResetToday} style={{ padding: '4px 9px', fontSize: 12 }}>
            回到今天
          </button>
        )}
      </div>

      <div ref={ref} style={{ width: '100%', height: 220 }} />

      <div className="hourly-summary">
        <span>
          最忙 <strong>{sum.busiest_hour >= 0 ? `${sum.busiest_hour}时` : '-'}</strong> ·{' '}
          <strong>{formatTokensShort(sum.busiest_tokens)}</strong>
        </span>
        <span>
          <strong>{sum.elapsed_hours}</strong> 小时中有 <strong>{sum.active_hours_count}</strong> 小时有用量
        </span>
        <span>
          每活跃小时 <strong>{formatTokensShort(sum.avg_per_active_hour)}</strong>
        </span>
        <span>
          <strong>{sum.above_30d_avg_count}</strong> 小时高于 30 天平均
        </span>
      </div>
    </div>
  )
}
