import React, { useEffect, useRef } from 'react'
import * as echarts from 'echarts'
import type { DashboardData } from '../api'
import { formatTokensCN } from '../utils/format'

interface Props {
  data: DashboardData
  drillDate: string
  onSelectDate: (date: string) => void
}

export const CalendarHeatmap: React.FC<Props> = ({ data, drillDate, onSelectDate }) => {
  const ref = useRef<HTMLDivElement>(null)

  useEffect(() => {
    if (!ref.current) return
    const chart = echarts.init(ref.current, undefined, { renderer: 'canvas' })

    const today = new Date()
    const endStr = `${today.getFullYear()}-${String(today.getMonth() + 1).padStart(2, '0')}-${String(today.getDate()).padStart(2, '0')}`
    const startDate = new Date(today)
    startDate.setDate(startDate.getDate() - 300) // ~10 months visible cleanly like Screenshot 1
    const startStr = `${startDate.getFullYear()}-${String(startDate.getMonth() + 1).padStart(2, '0')}-${String(startDate.getDate()).padStart(2, '0')}`

    const map = new Map<string, number>()
    let maxVal = 0
    for (const d of data.calendar_heatmap) {
      map.set(d.date, d.total_tokens)
      if (d.total_tokens > maxVal) maxVal = d.total_tokens
    }
    if (maxVal === 0) maxVal = 1

    const points: Array<[string, number]> = []
    for (let cur = new Date(startDate); cur <= today; cur.setDate(cur.getDate() + 1)) {
      const ds = `${cur.getFullYear()}-${String(cur.getMonth() + 1).padStart(2, '0')}-${String(cur.getDate()).padStart(2, '0')}`
      points.push([ds, map.get(ds) || 0])
    }

    chart.setOption({
      backgroundColor: 'transparent',
      tooltip: {
        backgroundColor: '#0e131f',
        borderColor: '#2a3752',
        textStyle: { color: '#e2e8f0', fontSize: 12 },
        formatter: (p: any) => {
          const [date, val] = p.value
          return `${date}<br/>当日用量: <b>${formatTokensCN(val)}</b><br/><span style="color:#8b99b3;font-size:11px;">点击查看当日每小时分布</span>`
        },
      },
      visualMap: {
        min: 0,
        max: maxVal,
        calculable: false,
        orient: 'horizontal',
        left: 'center',
        bottom: 0,
        itemWidth: 12,
        itemHeight: 80,
        text: [formatTokensCN(maxVal), '0'],
        textStyle: { color: '#8b99b3', fontSize: 11 },
        inRange: {
          color: ['#111827', '#172554', '#1d4ed8', '#3b82f6', '#93c5fd'],
        },
      },
      calendar: {
        top: 26,
        left: 34,
        right: 14,
        bottom: 40,
        range: [startStr, endStr],
        cellSize: ['auto', 17],
        splitLine: { show: false },
        itemStyle: {
          color: '#111827',
          borderColor: '#090b10',
          borderWidth: 2.5,
          borderRadius: 3,
        },
        yearLabel: { show: false },
        monthLabel: {
          nameMap: 'ZH',
          color: '#8b99b3',
          fontSize: 11,
        },
        dayLabel: {
          firstDay: 1,
          nameMap: ['日', '一', '二', '三', '四', '五', '六'],
          color: '#64748b',
          fontSize: 10.5,
        },
      },
      series: [
        {
          type: 'heatmap',
          coordinateSystem: 'calendar',
          data: points,
        },
      ],
    })

    chart.on('click', (params: any) => {
      if (params?.value?.[0]) {
        onSelectDate(String(params.value[0]))
      }
    })

    const onResize = () => chart.resize()
    window.addEventListener('resize', onResize)
    return () => {
      window.removeEventListener('resize', onResize)
      chart.dispose()
    }
  }, [data, onSelectDate])

  return (
    <div className="card">
      <div className="card-header">
        <div>
          <div className="card-title">每日用量日历热力图</div>
          <div className="card-subtitle">颜色深浅 = 当日 tokens · 点击任意日期下钻至下方 24 小时视图（当前: {drillDate}）</div>
        </div>
      </div>
      <div ref={ref} style={{ width: '100%', height: 225 }} />
    </div>
  )
}
