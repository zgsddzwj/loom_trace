export const PALETTE = [
  '#3b82f6', // blue
  '#10b981', // emerald
  '#f59e0b', // amber
  '#ec4899', // pink
  '#8b5cf6', // violet
  '#06b6d4', // cyan
  '#f97316', // orange
  '#84cc16', // lime
  '#6366f1', // indigo
  '#14b8a6', // teal
  '#64748b', // slate (other)
]

export function formatTokensCN(n: number, decimals = 2): string {
  if (!n || isNaN(n)) return '0'
  const abs = Math.abs(n)
  if (abs >= 1e8) {
    return `${(n / 1e8).toFixed(decimals)} 亿`
  }
  if (abs >= 1e4) {
    const val = n / 1e4
    return `${val >= 100 ? val.toFixed(1) : val.toFixed(decimals)} 万`
  }
  return Math.round(n).toLocaleString('zh-CN')
}

export function formatTokensShort(n: number): string {
  if (!n || isNaN(n)) return '0'
  const abs = Math.abs(n)
  if (abs >= 1e8) return `${(n / 1e8).toFixed(2)}亿`
  if (abs >= 1e4) return `${(n / 1e4).toFixed(abs >= 1e6 ? 0 : 1)}万`
  return Math.round(n).toLocaleString('zh-CN')
}

export function formatPct(ratio01: number): string {
  if (!ratio01 || isNaN(ratio01)) return '0.0%'
  return `${(ratio01 * 100).toFixed(1)}%`
}

export function formatUSD(usd: number): string {
  if (!usd || isNaN(usd)) return '$0.00'
  if (usd >= 1000) return `$${usd.toLocaleString('en-US', { maximumFractionDigits: 0 })}`
  return `$${usd.toFixed(2)}`
}

export function formatRelativeTime(unixSec: number): string {
  if (!unixSec) return '从未同步'
  const diff = Math.max(0, Math.floor(Date.now() / 1000) - unixSec)
  if (diff < 60) return '刚刚'
  if (diff < 3600) return `${Math.floor(diff / 60)} 分钟前`
  if (diff < 86400) return `${Math.floor(diff / 3600)} 小时前`
  return `${Math.floor(diff / 86400)} 天前`
}

export function formatHHMM(unixSec: number): string {
  if (!unixSec) return '--:--'
  const d = new Date(unixSec * 1000)
  return `${String(d.getHours()).padStart(2, '0')}:${String(d.getMinutes()).padStart(2, '0')}`
}
