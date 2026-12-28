import React, { useEffect, useRef } from 'react'
import * as echarts from 'echarts'
import type { DashboardData } from '../api'
import { formatTokensCN, formatTokensShort } from '../utils/format'

interface Props {
  data: DashboardData
}

export const IoCacheDualChart: React.FC<Props> = ({ data }) => {
  const ref = useRef<HTMLDivElement>(null)

  useEffect(() => {
    if (!ref.current) return
    const chart = echarts.init(ref.current, undefined, { renderer: 'canvas' })
    const dates = data.daily_io_cache.map((d) => d.date)
    const inputs = data.daily_io_cache.map((d) => d.input_tokens)
    const outputs = data.daily_io_cache.map((d) => d.output_tokens)
    const hitRates = data.daily_io_cache.map((d) => d.cache_hit_rate)

    chart.setOption({
      backgroundColor: 'transparent',
      tooltip: {
        trigger: 'axis',
        backgroundColor: '#0e131f',
        borderColor: '#2a3752',
        textStyle: { color: '#e2e8f0', fontSize: 12 },
        formatter: (params: any) => {
          if (!Array.isArray(params) || !params.length) return ''
          const title = params[0].axisValue
          return `<div style="min-width:170px">
            <div style="font-weight:600;margin-bottom:4px;">${title}</div>
            ${params.map((p: any) => {
              const val = p.seriesName === '缓存命中率' ? `${Number(p.value).toFixed(1)}%` : formatTokensCN(p.value)
              return `<div style="display:flex;justify-content:space-between;gap:14px;margin-top:2px;">
                <span><span style="display:inline-block;width:8px;height:8px;border-radius:50%;background:${p.color};margin-right:6px;"></span>${p.seriesName}</span>
                <b>${val}</b>
              </div>`
            }).join('')}
          </div>`
        },
      },
      legend: {
        top: 0,
        right: 8,
        textStyle: { color: '#94a3b8', fontSize: 11.5 },
        itemWidth: 10,
        itemHeight: 10,
      },
      grid: { left: 56, right: 44, top: 34, bottom: 28 },
      xAxis: {
        type: 'category',
        data: dates,
        axisLine: { lineStyle: { color: '#1e273a' } },
        axisLabel: { color: '#8b99b3', fontSize: 11 },
      },
      yAxis: [
        {
          type: 'value',
          splitLine: { lineStyle: { color: 'rgba(255,255,255,0.05)' } },
          axisLabel: { color: '#8b99b3', fontSize: 11, formatter: (v: number) => formatTokensShort(v) },
        },
        {
          type: 'value',
          min: 0,
          max: 100,
          splitLine: { show: false },
          axisLabel: { color: '#a78bfa', fontSize: 11, formatter: '{value}%' },
        },
      ],
      series: [
        {
          name: '输入',
          type: 'line',
          smooth: true,
          showSymbol: false,
          lineStyle: { width: 1.8, color: '#38bdf8' },
          areaStyle: {
            color: new echarts.graphic.LinearGradient(0, 0, 0, 1, [
              { offset: 0, color: 'rgba(56, 189, 248, 0.35)' },
              { offset: 1, color: 'rgba(56, 189, 248, 0.02)' },
            ]),
          },
          data: inputs,
        },
        {
          name: '输出',
          type: 'line',
          smooth: true,
          showSymbol: false,
          lineStyle: { width: 1.8, color: '#34d399' },
          areaStyle: {
            color: new echarts.graphic.LinearGradient(0, 0, 0, 1, [
              { offset: 0, color: 'rgba(52, 211, 153, 0.25)' },
              { offset: 1, color: 'rgba(52, 211, 153, 0.01)' },
            ]),
          },
          data: outputs,
        },
        {
          name: '缓存命中率',
          type: 'line',
          yAxisIndex: 1,
          smooth: false,
          showSymbol: false,
          lineStyle: { width: 1.6, type: 'dashed', color: '#a78bfa' },
          itemStyle: { color: '#a78bfa' },
          data: hitRates,
        },
      ],
    })

    const onResize = () => chart.resize()
    window.addEventListener('resize', onResize)
    return () => {
      window.removeEventListener('resize', onResize)
      chart.dispose()
    }
  }, [data])

  return (
    <div className="card">
      <div className="card-header">
        <div>
          <div className="card-title">输入 / 输出 / 缓存命中率</div>
          <div className="card-subtitle">左轴为输入输出 Tokens，右轴虚线为 Prompt Cache 命中率趋势</div>
        </div>
      </div>
      <div ref={ref} style={{ width: '100%', height: 225 }} />
    </div>
  )
}
