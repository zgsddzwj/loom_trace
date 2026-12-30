const PALETTE = [
  '#3b82f6', '#10b981', '#f59e0b', '#ec4899', '#8b5cf6',
  '#06b6d4', '#f97316', '#84cc16', '#6366f1', '#14b8a6',
]

function formatTokensCN(n, decimals = 2) {
  if (!n || isNaN(n)) return '0'
  const abs = Math.abs(n)
  if (abs >= 1e8) return `${(n / 1e8).toFixed(decimals)} 亿`
  if (abs >= 1e4) {
    const v = n / 1e4
    return `${v >= 100 ? v.toFixed(1) : v.toFixed(decimals)} 万`
  }
  return Math.round(n).toLocaleString('en-US')
}

function formatTokensShort(n) {
  if (!n || isNaN(n)) return '0'
  const abs = Math.abs(n)
  if (abs >= 1e8) return `${(n / 1e8).toFixed(2)}亿`
  if (abs >= 1e4) return `${(n / 1e4).toFixed(abs >= 1e6 ? 0 : 1)}万`
  return Math.round(n).toLocaleString('en-US')
}

function formatHHMM(sec) {
  if (!sec) return '--:--'
  const d = new Date(sec * 1000)
  const hh = String(d.getHours()).padStart(2, '0')
  const mm = String(d.getMinutes()).padStart(2, '0')
  return `${hh}:${mm}`
}

function formatHHMMSS(sec) {
  if (!sec) return '--:--:--'
  const d = new Date(sec * 1000)
  const hh = String(d.getHours()).padStart(2, '0')
  const mm = String(d.getMinutes()).padStart(2, '0')
  const ss = String(d.getSeconds()).padStart(2, '0')
  return `${hh}:${mm}:${ss}`
}

function formatRelative(sec) {
  if (!sec) return '从未同步'
  const diff = Math.max(0, Math.floor(Date.now() / 1000) - sec)
  if (diff < 60) return '刚刚'
  if (diff < 3600) return `${Math.floor(diff / 60)}分钟前`
  if (diff < 86400) return `${Math.floor(diff / 3600)}小时前`
  return `${Math.floor(diff / 86400)}天前`
}

module.exports = {
  PALETTE,
  formatTokensCN,
  formatTokensShort,
  formatHHMM,
  formatHHMMSS,
  formatRelative,
}
