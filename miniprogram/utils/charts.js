const { formatTokensShort, PALETTE } = require('./format')

function withCanvas(component, selector, drawFn) {
  const query = component.createSelectorQuery()
  query.select(selector).fields({ node: true, size: true }).exec((res) => {
    if (!res || !res[0] || !res[0].node) return
    const canvas = res[0].node
    const width = res[0].width
    const height = res[0].height
    const dpr = wx.getWindowInfo ? wx.getWindowInfo().pixelRatio : 2
    canvas.width = Math.max(1, Math.floor(width * dpr))
    canvas.height = Math.max(1, Math.floor(height * dpr))
    const ctx = canvas.getContext('2d')
    ctx.scale(dpr, dpr)
    ctx.clearRect(0, 0, width, height)
    drawFn(ctx, width, height)
  })
}

function drawDualRing(component, selector, outerPct, innerPct, outerColor = '#3b82f6', innerColor = '#38bdf8') {
  withCanvas(component, selector, (ctx, w, h) => {
    const cx = w / 2
    const cy = h / 2
    const rOuter = Math.min(w, h) * 0.41
    const rInner = Math.min(w, h) * 0.28
    const start = -Math.PI / 2

    const ring = (r, lw, pct, color) => {
      ctx.beginPath()
      ctx.arc(cx, cy, r, 0, Math.PI * 2)
      ctx.strokeStyle = '#1e293b'
      ctx.lineWidth = lw
      ctx.stroke()

      const clamped = Math.max(0, Math.min(100, Number(pct) || 0))
      if (clamped > 0) {
        ctx.beginPath()
        ctx.arc(cx, cy, r, start, start + (Math.PI * 2 * clamped) / 100)
        ctx.strokeStyle = color
        ctx.lineWidth = lw
        ctx.lineCap = 'round'
        ctx.stroke()
      }
    }

    ring(rOuter, 5.5, outerPct, outerColor)
    ring(rInner, 4.8, innerPct, innerColor)
  })
}

function drawHourlyBars(component, selector, hours, currentHour, isToday) {
  withCanvas(component, selector, (ctx, w, h) => {
    if (!hours || !hours.length) return
    const padL = 44
    const padR = 10
    const padT = 22
    const padB = 22
    const plotW = w - padL - padR
    const plotH = h - padT - padB

    let maxV = 0
    let peakIdx = -1
    hours.forEach((b, i) => {
      if (b.tokens > maxV) {
        maxV = b.tokens
        peakIdx = i
      }
      if (b.avg_30d_tokens > maxV) maxV = b.avg_30d_tokens
    })
    if (maxV <= 0) maxV = 1

    // Grid lines
    ctx.strokeStyle = 'rgba(255,255,255,0.07)'
    ctx.lineWidth = 1
    ctx.fillStyle = '#64748b'
    ctx.font = '10px sans-serif'
    ctx.textAlign = 'right'
    ;[0, 0.5, 1].forEach((ratio) => {
      const y = padT + plotH * (1 - ratio)
      ctx.beginPath()
      ctx.moveTo(padL, y)
      ctx.lineTo(w - padR, y)
      ctx.stroke()
      ctx.fillText(ratio === 0 ? '0' : formatTokensShort(maxV * ratio), padL - 5, y + 3)
    })

    const step = plotW / 24
    const barW = Math.max(4, step * 0.62)

    hours.forEach((b, i) => {
      const x = padL + i * step + (step - barW) / 2
      const bh = (b.tokens / maxV) * plotH
      const y = padT + plotH - bh

      if (b.tokens > 0) {
        ctx.fillStyle = '#ec4899'
        ctx.fillRect(x, y, barW, Math.max(2, bh))
      }

      // 30-day average tick bar
      const avgY = padT + plotH - (b.avg_30d_tokens / maxV) * plotH
      ctx.fillStyle = 'rgba(226,232,240,0.75)'
      ctx.fillRect(x - 1, avgY - 1, barW + 2, 2)

      // Peak label
      if (i === peakIdx && b.tokens > 0) {
        ctx.fillStyle = '#f8fafc'
        ctx.font = 'bold 10px sans-serif'
        ctx.textAlign = 'center'
        ctx.fillText(formatTokensShort(b.tokens), x + barW / 2, Math.max(11, y - 5))
      }

      // X axis labels every 3h (supports both 0..23 day view and rolling 24h labels)
      if (i % 3 === 0) {
        ctx.fillStyle = '#8b99b3'
        ctx.font = '10px sans-serif'
        ctx.textAlign = 'center'
        ctx.fillText(b.label || `${b.hour}时`, x + barW / 2, h - 5)
      }
    })

    // Dashed "现在" vertical indicator
    if (isToday && currentHour >= 0 && currentHour < 24) {
      const cx = padL + currentHour * step + step / 2
      ctx.save()
      ctx.setLineDash([3, 3])
      ctx.strokeStyle = '#64748b'
      ctx.beginPath()
      ctx.moveTo(cx, padT)
      ctx.lineTo(cx, padT + plotH)
      ctx.stroke()
      ctx.restore()
      ctx.fillStyle = '#94a3b8'
      ctx.font = '10px sans-serif'
      ctx.textAlign = 'right'
      ctx.fillText('现在', cx - 3, padT + 10)
    }
  })
}

function drawDonut(component, selector, items, centerLabel) {
  withCanvas(component, selector, (ctx, w, h) => {
    const cx = w / 2
    const cy = h / 2
    const outerR = Math.min(w, h) * 0.42
    const innerR = outerR * 0.64
    const total = (items || []).reduce((acc, it) => acc + (it.total_tokens || 0), 0)

    if (!total) {
      ctx.beginPath()
      ctx.arc(cx, cy, outerR, 0, Math.PI * 2)
      ctx.strokeStyle = '#1e293b'
      ctx.lineWidth = outerR - innerR
      ctx.stroke()
    } else {
      let angle = -Math.PI / 2
      items.slice(0, 8).forEach((it, idx) => {
        const sweep = (it.total_tokens / total) * Math.PI * 2
        ctx.beginPath()
        ctx.arc(cx, cy, (outerR + innerR) / 2, angle, angle + sweep)
        ctx.strokeStyle = PALETTE[idx % PALETTE.length]
        ctx.lineWidth = outerR - innerR
        ctx.stroke()
        angle += sweep
      })
    }

    ctx.fillStyle = '#f8fafc'
    ctx.font = 'bold 16px sans-serif'
    ctx.textAlign = 'center'
    ctx.fillText(centerLabel || '0', cx, cy + 3)
    ctx.fillStyle = '#8b99b3'
    ctx.font = '10px sans-serif'
    ctx.fillText('总 tokens', cx, cy + 19)
  })
}

function drawMiniHeatmap(component, selector, days) {
  withCanvas(component, selector, (ctx, w, h) => {
    const map = {}
    let maxV = 1
    ;(days || []).forEach((d) => {
      map[d.date] = d.total_tokens
      if (d.total_tokens > maxV) maxV = d.total_tokens
    })

    const cols = 15 // last 15 weeks (~105 days)
    const rows = 7
    const gap = 3
    const cell = Math.min((w - gap * (cols - 1)) / cols, (h - gap * (rows - 1)) / rows)
    const startX = (w - (cols * cell + (cols - 1) * gap)) / 2
    const startY = (h - (rows * cell + (rows - 1) * gap)) / 2

    const today = new Date()
    const totalCells = cols * rows
    const colors = ['#111827', '#172554', '#1d4ed8', '#3b82f6', '#93c5fd']

    for (let i = 0; i < totalCells; i++) {
      const offset = totalCells - 1 - i
      const d = new Date(today.getTime() - offset * 86400000)
      const ds = `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`
      const val = map[ds] || 0
      const level = val <= 0 ? 0 : Math.min(4, Math.ceil((val / maxV) * 4))
      const col = Math.floor(i / rows)
      const row = i % rows
      ctx.fillStyle = colors[level]
      ctx.fillRect(startX + col * (cell + gap), startY + row * (cell + gap), cell, cell)
    }
  })
}

function drawDailyBars(component, selector, items, avgVal) {
  withCanvas(component, selector, (ctx, w, h) => {
    if (!items || !items.length) return
    const padL = 44
    const padR = 12
    const padT = 22
    const padB = 22
    const plotW = w - padL - padR
    const plotH = h - padT - padB

    let maxV = avgVal || 0
    let peakIdx = -1
    let peakV = 0
    items.forEach((it, i) => {
      if (it.tokens > maxV) maxV = it.tokens
      if (it.tokens > peakV) {
        peakV = it.tokens
        peakIdx = i
      }
    })
    if (maxV <= 0) maxV = 1

    // Horizontal grid lines
    ctx.strokeStyle = 'rgba(255,255,255,0.07)'
    ctx.lineWidth = 1
    ctx.fillStyle = '#64748b'
    ctx.font = '10px sans-serif'
    ctx.textAlign = 'right'
    ;[0, 0.5, 1].forEach((ratio) => {
      const y = padT + plotH * (1 - ratio)
      ctx.beginPath()
      ctx.moveTo(padL, y)
      ctx.lineTo(w - padR, y)
      ctx.stroke()
      ctx.fillText(ratio === 0 ? '0' : formatTokensShort(maxV * ratio), padL - 5, y + 3)
    })

    const count = items.length
    const step = plotW / count
    const barW = Math.max(3, Math.min(26, step * (count <= 10 ? 0.56 : 0.68)))
    const labelEvery = count <= 7 ? 1 : count <= 14 ? 2 : Math.ceil(count / 5)

    items.forEach((it, i) => {
      const x = padL + i * step + (step - barW) / 2
      const bh = (it.tokens / maxV) * plotH
      const y = padT + plotH - bh

      if (it.tokens > 0) {
        ctx.fillStyle = i === peakIdx ? '#ec4899' : '#3b82f6'
        ctx.fillRect(x, y, barW, Math.max(2, bh))
      } else {
        ctx.fillStyle = '#1e293b'
        ctx.fillRect(x, padT + plotH - 2, barW, 2)
      }

      // Peak value label on top
      if (i === peakIdx && it.tokens > 0) {
        ctx.fillStyle = '#f8fafc'
        ctx.font = 'bold 10px sans-serif'
        ctx.textAlign = 'center'
        const labelX = Math.max(padL + 22, Math.min(w - padR - 22, x + barW / 2))
        ctx.fillText(formatTokensShort(it.tokens), labelX, Math.max(11, y - 5))
      }

      // X-axis date labels (evenly spaced, always avoid overlapping last)
      const isLast = i === count - 1
      if (i % labelEvery === 0 || (isLast && count - 1 - Math.floor((count - 1) / labelEvery) * labelEvery >= Math.ceil(labelEvery / 2))) {
        ctx.fillStyle = '#8b99b3'
        ctx.font = '10px sans-serif'
        ctx.textAlign = 'center'
        const tx = Math.max(padL + 14, Math.min(w - padR - 14, x + barW / 2))
        ctx.fillText(it.label, tx, h - 5)
      }
    })

    // Dashed daily/monthly average reference line
    if (avgVal > 0 && avgVal <= maxV) {
      const ay = padT + plotH - (avgVal / maxV) * plotH
      ctx.save()
      ctx.setLineDash([4, 3])
      ctx.strokeStyle = 'rgba(226, 232, 240, 0.55)'
      ctx.lineWidth = 1
      ctx.beginPath()
      ctx.moveTo(padL, ay)
      ctx.lineTo(w - padR, ay)
      ctx.stroke()
      ctx.restore()
    }
  })
}

module.exports = {
  drawDualRing,
  drawHourlyBars,
  drawDailyBars,
  drawDonut,
  drawMiniHeatmap,
}
