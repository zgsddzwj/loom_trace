import React, { useState } from 'react'
import { Settings, Plus, Trash2, X } from 'lucide-react'
import type { DashboardData, QuotaRule } from '../api'
import { deleteQuotaRule, listQuotaRules, saveQuotaRule } from '../api'
import { formatHHMM, formatTokensShort } from '../utils/format'

interface Props {
  data: DashboardData
  onChanged: () => void
}

const DualRingSVG: React.FC<{
  outerPct: number
  innerPct: number
  outerColor?: string
  innerColor?: string
}> = ({ outerPct, innerPct, outerColor = '#3b82f6', innerColor = '#38bdf8' }) => {
  const r1 = 23
  const r2 = 16
  const c1 = 2 * Math.PI * r1
  const c2 = 2 * Math.PI * r2
  const o1 = c1 * (1 - Math.max(0, Math.min(100, outerPct)) / 100)
  const o2 = c2 * (1 - Math.max(0, Math.min(100, innerPct)) / 100)

  return (
    <svg width="58" height="58" viewBox="0 0 58 58" style={{ flexShrink: 0 }}>
      <circle cx="29" cy="29" r={r1} fill="none" stroke="#1e293b" strokeWidth="5" />
      <circle
        cx="29" cy="29" r={r1} fill="none" stroke={outerColor} strokeWidth="5"
        strokeDasharray={c1} strokeDashoffset={o1} strokeLinecap="round"
        transform="rotate(-90 29 29)"
      />
      <circle cx="29" cy="29" r={r2} fill="none" stroke="#1e293b" strokeWidth="4.5" />
      <circle
        cx="29" cy="29" r={r2} fill="none" stroke={innerColor} strokeWidth="4.5"
        strokeDasharray={c2} strokeDashoffset={o2} strokeLinecap="round"
        transform="rotate(-90 29 29)"
      />
    </svg>
  )
}

export const QuotaRingsPanel: React.FC<Props> = ({ data, onChanged }) => {
  const [showRemaining, setShowRemaining] = useState(false)
  const [showModal, setShowModal] = useState(false)
  const [rules, setRules] = useState<QuotaRule[]>([])
  const [form, setForm] = useState<QuotaRule>({
    title: '智谱 GLM Coding Plan',
    harness_filter: 'claude-code',
    model_filter: 'GLM',
    plan_badge: 'Coding Plan',
    short_window_hours: 5,
    short_token_limit: 80000000,
    long_window_hours: 168,
    long_token_limit: 800000000,
    enabled: true,
  })

  const openRulesModal = async () => {
    setShowModal(true)
    try {
      const r = await listQuotaRules()
      setRules(r.rules || [])
    } catch {
      // ignore
    }
  }

  const handleSaveRule = async (e: React.FormEvent) => {
    e.preventDefault()
    if (!form.title.trim()) return
    await saveQuotaRule(form)
    const r = await listQuotaRules()
    setRules(r.rules || [])
    onChanged()
  }

  const handleDeleteRule = async (id: string) => {
    await deleteQuotaRule(id)
    setRules((prev) => prev.filter((x) => x.id !== id))
    onChanged()
  }

  const hp = data.hourly_profile.summary
  const busiestRange =
    hp.busiest_hour >= 0
      ? `${String(hp.busiest_hour).padStart(2, '0')}:00-${String(hp.busiest_hour + 1).padStart(2, '0')}:00`
      : '-'

  return (
    <div className="card">
      <div className="card-header">
        <div>
          <div className="card-title">套餐限额 & 今日效率</div>
          <div className="card-subtitle">同步于 {formatHHMM(data.synced_at)} · 双环展示 7 天(外环) / 5 小时(内环)</div>
        </div>
        <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
          <div className="pill-group">
            <button className={`pill-btn ${!showRemaining ? 'active' : ''}`} onClick={() => setShowRemaining(false)}>
              已用
            </button>
            <button className={`pill-btn ${showRemaining ? 'active' : ''}`} onClick={() => setShowRemaining(true)}>
              剩余
            </button>
          </div>
          <button className="action-btn" onClick={openRulesModal} title="配置自定义套餐限额">
            <Settings size={13} />
            <span>配额规则</span>
          </button>
        </div>
      </div>

      <div className="quota-grid">
        {data.quotas.slice(0, 4).map((q, idx) => {
          const sPct = showRemaining ? Math.max(0, 100 - q.short_used_pct) : q.short_used_pct
          const lPct = showRemaining ? Math.max(0, 100 - q.long_used_pct) : q.long_used_pct
          const ringColors = [
            ['#3b82f6', '#38bdf8'],
            ['#8b5cf6', '#ec4899'],
            ['#f59e0b', '#fbbf24'],
            ['#10b981', '#34d399'],
          ][idx % 4]
          const displayTitle =
            q.group_label && q.group_label !== '默认池' && !q.provider.includes(q.group_label)
              ? `${q.provider.replace(/^Google\s+/i, '')} · ${q.group_label}`
              : q.provider
          return (
            <div className="quota-card" key={q.id || `${q.provider}-${idx}`}>
              <div className="quota-card-top">
                <div style={{ fontWeight: 600, fontSize: 13.5, overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }} title={displayTitle}>
                  {displayTitle}
                </div>
                <span className="quota-badge">{q.plan_badge}</span>
              </div>
              <div style={{ display: 'flex', alignItems: 'center', gap: 12 }}>
                <DualRingSVG outerPct={lPct} innerPct={sPct} outerColor={ringColors[0]} innerColor={ringColors[1]} />
                <div style={{ flex: 1, fontSize: 12.5 }}>
                  <div style={{ display: 'flex', justifyContent: 'space-between', marginBottom: 4 }}>
                    <span style={{ color: 'var(--muted)' }}>{q.long_label || '7天'}</span>
                    <strong>{Math.round(lPct)}%</strong>
                  </div>
                  <div style={{ display: 'flex', justifyContent: 'space-between' }}>
                    <span style={{ color: 'var(--muted)' }}>{q.short_label || '5小时'}</span>
                    <strong>{Math.round(sPct)}%</strong>
                  </div>
                  <div style={{ fontSize: 11, color: 'var(--dim)', marginTop: 4 }}>
                    {q.source === 'cli' || q.source === 'rate_limit' ? '官方实测配额' : '自定义套餐'}
                  </div>
                </div>
              </div>
            </div>
          )
        })}
        {data.quotas.length === 0 && (
          <div style={{ gridColumn: '1 / -1', background: '#131824', border: '1px dashed var(--border)', borderRadius: 12, padding: '16px 14px', fontSize: 12.5, color: 'var(--muted)', textAlign: 'center' }}>
            暂无官方实测配额；支持实测的 CLI 上报后将自动显示，也可点击右上角「配额规则」手动配置套餐额度。
          </div>
        )}
      </div>

      {/* 2x2 Efficiency grid matching Screenshot 3 bottom */}
      <div className="eff-grid">
        <div className="eff-cell">
          <div className="eff-val">{formatTokensShort(data.today_tokens)}</div>
          <div className="eff-lbl">Token · 今天</div>
        </div>
        <div className="eff-cell">
          <div className="eff-val">{formatTokensShort(hp.avg_per_active_hour)}</div>
          <div className="eff-lbl">每个活跃小时 · {hp.active_hours_count} 个活跃小时</div>
        </div>
        <div className="eff-cell">
          <div className="eff-val">{formatTokensShort(hp.busiest_tokens)}</div>
          <div className="eff-lbl">用量最多的一小时 · {busiestRange}</div>
        </div>
        <div className="eff-cell">
          <div className="eff-val">{hp.total_day_requests.toLocaleString('zh-CN')}</div>
          <div className="eff-lbl">请求 · 每个活跃小时 {hp.req_per_active_hour}</div>
        </div>
      </div>

      {showModal && (
        <div className="modal-backdrop" onClick={() => setShowModal(false)}>
          <div className="modal-panel" onClick={(e) => e.stopPropagation()}>
            <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: 14 }}>
              <div style={{ fontSize: 16, fontWeight: 700 }}>自定义套餐配额规则（5小时 / 7天 / 30天）</div>
              <button className="action-btn" onClick={() => setShowModal(false)}><X size={14} /></button>
            </div>

            <form onSubmit={handleSaveRule} style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: 10, marginBottom: 18 }}>
              <input className="select-pill" style={{ maxWidth: 'none' }} placeholder="套餐名称（如 智谱 GLM Plan）" value={form.title} onChange={(e) => setForm({ ...form, title: e.target.value })} />
              <input className="select-pill" style={{ maxWidth: 'none' }} placeholder="徽章（如 AI Ultra / Pro）" value={form.plan_badge} onChange={(e) => setForm({ ...form, plan_badge: e.target.value })} />
              <input className="select-pill" style={{ maxWidth: 'none' }} placeholder="限定 Harness（留空为全部）" value={form.harness_filter} onChange={(e) => setForm({ ...form, harness_filter: e.target.value })} />
              <input className="select-pill" style={{ maxWidth: 'none' }} placeholder="限定模型关键词（如 GLM / Claude）" value={form.model_filter} onChange={(e) => setForm({ ...form, model_filter: e.target.value })} />
              <input className="select-pill" style={{ maxWidth: 'none' }} type="number" placeholder="短期额度(Tokens)" value={form.short_token_limit} onChange={(e) => setForm({ ...form, short_token_limit: Number(e.target.value) })} />
              <input className="select-pill" style={{ maxWidth: 'none' }} type="number" placeholder="长期额度(Tokens)" value={form.long_token_limit} onChange={(e) => setForm({ ...form, long_token_limit: Number(e.target.value) })} />
              <button type="submit" className="action-btn primary" style={{ gridColumn: '1 / -1', justifyContent: 'center' }}>
                <Plus size={14} /> 保存配额规则
              </button>
            </form>

            <div style={{ fontSize: 13, color: 'var(--muted)', marginBottom: 8 }}>已保存规则 ({rules.length})</div>
            <div style={{ display: 'flex', flexDirection: 'column', gap: 8 }}>
              {rules.map((r) => (
                <div key={r.id} style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', background: '#0b0f18', padding: '8px 12px', borderRadius: 10, border: '1px solid var(--border)' }}>
                  <div>
                    <div style={{ fontSize: 13.5, fontWeight: 600 }}>{r.title} <span className="quota-badge" style={{ marginLeft: 6 }}>{r.plan_badge}</span></div>
                    <div style={{ fontSize: 11.5, color: 'var(--muted)', marginTop: 2 }}>
                      过滤: {r.harness_filter || '全部Harness'} / {r.model_filter || '全部模型'} · 5h上限 {formatTokensShort(r.short_token_limit)} · 7d上限 {formatTokensShort(r.long_token_limit)}
                    </div>
                  </div>
                  <button className="action-btn" onClick={() => r.id && handleDeleteRule(r.id)} style={{ color: '#f87171' }}>
                    <Trash2 size={13} />
                  </button>
                </div>
              ))}
              {rules.length === 0 && <div style={{ fontSize: 12.5, color: 'var(--dim)' }}>暂未添加自定义规则；仅展示官方实测配额。</div>}
            </div>
          </div>
        </div>
      )}
    </div>
  )
}
