import React, { useState } from 'react'
import { Lock, ArrowRight, ShieldCheck } from 'lucide-react'
import { loginWithPasscode } from '../api'

interface Props {
  onSuccess: () => void
}

export const LoginGate: React.FC<Props> = ({ onSuccess }) => {
  const [passcode, setPasscode] = useState('')
  const [error, setError] = useState('')
  const [loading, setLoading] = useState(false)

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault()
    if (!passcode.trim()) return
    setLoading(true)
    setError('')
    try {
      await loginWithPasscode(passcode.trim())
      onSuccess()
    } catch (err: any) {
      setError(err.message || '认证失败')
    } finally {
      setLoading(false)
    }
  }

  return (
    <div style={{ minHeight: '100vh', display: 'flex', alignItems: 'center', justifyContent: 'center', padding: 20 }}>
      <div className="card" style={{ width: '100%', maxWidth: 400, padding: '28px 26px' }}>
        <div style={{ display: 'flex', alignItems: 'center', gap: 10, marginBottom: 8 }}>
          <div className="kpi-icon" style={{ width: 34, height: 34, borderRadius: 10 }}>
            <ShieldCheck size={19} />
          </div>
          <div>
            <div style={{ fontSize: 18, fontWeight: 700 }}>LoomTrace</div>
            <div style={{ fontSize: 12, color: 'var(--muted)' }}>全平台 AI Harness 用量监控中心</div>
          </div>
        </div>

        <p style={{ fontSize: 13, color: 'var(--muted)', lineHeight: 1.6, margin: '14px 0 18px' }}>
          输入一次访问口令即可持久免登，随时查看 Windows / Mac / Linux 服务器汇总的历史 Token 与套餐限额。
        </p>

        <form onSubmit={handleSubmit}>
          <div style={{ position: 'relative', marginBottom: 14 }}>
            <Lock size={15} style={{ position: 'absolute', left: 12, top: '50%', transform: 'translateY(-50%)', color: 'var(--muted)' }} />
            <input
              type="password"
              value={passcode}
              onChange={(e) => setPasscode(e.target.value)}
              placeholder="输入访问口令"
              autoFocus
              style={{
                width: '100%',
                background: '#080b12',
                border: '1px solid var(--border-hi)',
                borderRadius: 10,
                padding: '11px 12px 11px 36px',
                color: 'var(--text)',
                fontSize: 14,
                outline: 'none',
              }}
            />
          </div>
          {error && <div style={{ color: '#f87171', fontSize: 12.5, marginBottom: 12 }}>{error}</div>}
          <button
            type="submit"
            disabled={loading}
            className="action-btn primary"
            style={{ width: '100%', justifyContent: 'center', padding: '10px 14px', fontSize: 14 }}
          >
            {loading ? '验证中...' : '进入监控看板'}
            <ArrowRight size={15} />
          </button>
        </form>
      </div>
    </div>
  )
}
