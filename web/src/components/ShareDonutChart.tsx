import React, { useEffect, useRef } from 'react'
import * as echarts from 'echarts'
import type { DashboardData, GroupByMode, MetricMode } from '../api'
import { formatTokensCN, formatUSD, PALETTE } from '../utils/format'

interface Props {
  data: DashboardData
  metric: MetricMode
  groupBy: GroupByMode
  onPickSlice?: (key: string) => void
}

export const ShareDonutChart: React.FC<Props> = ({ data, metric, groupBy, onPickSlice }) => {
  const ref = useRef<HTMLDivElement>(null)

  useEffect(() => {
    if (!ref.current) return
    const chart = echarts.init(ref.current, undefined, { renderer: 'canvas' })
    const isCost = metric === 'cost'

    const getVal = (b: DashboardData['breakdown'][number]) => {
      switch (metric) {
        case 'input': return b.input_tokens
        case 'output': return b.output_tokens
        case 'cache': return b.cache_read_tokens
        case 'reasoning': return b.reasoning_tokens
        case 'cost': return b.cost_usd
        default: return b.total_tokens
      }
    }

    const sorted = [...data.breakdown]
      .map((b) => ({ ...b, val: getVal(b) }))
      .filter((b) => b.val > 0)
      .sort((a, b) => b.val - a.val)

    const top = sorted.slice(0, 8)
    const restSum = sorted.slice(8).reduce((acc, b) => acc + b.val, 0)
    const pieData = top.map((b, idx) => ({
      name: b.label,
      value: b.val,
      key: b.key,
      itemStyle: { color: PALETTE[idx % PALETTE.length] },
    }))
    if (restSum > 0) {
      pieData.push({
        name: '其他',
        value: restSum,
        key: '__other__',
        itemStyle: { color: PALETTE[10] },
      })
    }

    const total = pieData.reduce((acc, p) => acc + p.value, 0)
    const centerVal = isCost ? formatUSD(total) : formatTokensCN(total)
    const centerSub =
      metric === 'input' ? '输入 tokens' :
      metric === 'output' ? '输出 tokens' :
      metric === 'cache' ? '缓存命中' :
      metric === 'reasoning' ? '推理 tokens' :
      metric === 'cost' ? 'API 估值' : '总 tokens'

    chart.setOption({
      backgroundColor: 'transparent',
      tooltip: {
        trigger: 'item',
        backgroundColor: '#0e131f',
        borderColor: '#2a3752',
        textStyle: { color: '#e2e8f0', fontSize: 12 },
        formatter: (p: any) =>
          `${p.name}<br/><b>${isCost ? formatUSD(p.value) : formatTokensCN(p.value)}</b> (${p.percent}%)`,
      },
      legend: {
        type: 'scroll',
        bottom: 0,
        textStyle: { color: '#94a3b8', fontSize: 11.5 },
        pageIconColor: '#60a5fa',
        pageTextStyle: { color: '#94a3b8' },
        itemWidth: 10,
        itemHeight: 10,
      },
      title: {
        text: centerVal,
        subtext: centerSub,
        left: 'center',
        top: '39%',
        textStyle: { color: '#f8fafc', fontSize: 19, fontWeight: 700 },
        subtextStyle: { color: '#8b99b3', fontSize: 12 },
      },
      series: [
        {
          type: 'pie',
          radius: ['52%', '74%'],
          center: ['50%', '45%'],
          avoidLabelOverlap: true,
          itemStyle: { borderColor: '#0f131d', borderWidth: 2 },
          label: {
            color: '#cbd5e1',
            fontSize: 11,
            formatter: (p: any) => (p.percent >= 4 ? `${p.percent}%` : ''),
          },
          labelLine: { length: 10, length2: 8, lineStyle: { color: '#475569' } },
          data: pieData,
        },
      ],
    })

    chart.on('click', (params: any) => {
      if (onPickSlice && params?.data?.key && params.data.key !== '__other__') {
        onPickSlice(params.data.key)
      }
    })

    const onResize = () => chart.resize()
    window.addEventListener('resize', onResize)
    return () => {
      window.removeEventListener('resize', onResize)
      chart.dispose()
    }
  }, [data, metric, groupBy, onPickSlice])

  const dimTitle = groupBy === 'harness' ? 'Harness 占比' : groupBy === 'device' ? '设备占比' : '模型占比'

  return (
    <div className="card">
      <div className="card-header">
        <div>
          <div className="card-title">{dimTitle}</div>
          <div className="card-subtitle">随筛选联动 · 点击扇区可下钻筛选</div>
        </div>
      </div>
      <div ref={ref} style={{ width: '100%', height: 320 }} />
    </div>
  )
}
