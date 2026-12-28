import React, { useState } from 'react'
import { X, Copy, Check, Plus, Trash2, Terminal, Laptop, Server } from 'lucide-react'
import type { DeviceInfo } from '../api'
import { approvePairCode, createPairCode, deleteDevice } from '../api'
import { formatRelativeTime } from '../utils/format'

interface Props {
  devices: DeviceInfo[]
  onClose: () => void
  onChanged: () => void
}

export const DeviceModal: React.FC<Props> = ({ devices, onClose, onChanged }) => {
  const [devName, setDevName] = useState('')
  const [pairInfo, setPairInfo] = useState<{ code: string; unix_cmd: string; windows_cmd: string } | null>(null)
  const [approveInput, setApproveInput] = useState('')
  const [approveMsg, setApproveMsg] = useState('')
  const [copiedKey, setCopiedKey] = useState('')
  const [loading, setLoading] = useState(false)

  const handleGenerate = async () => {
    setLoading(true)
    try {
      const res = await createPairCode(devName.trim())
      setPairInfo(res)
    } finally {
      setLoading(false)
    }
  }

  const handleApprove = async (e: React.FormEvent) => {
    e.preventDefault()
    if (!approveInput.trim()) return
    setApproveMsg('')
    try {
      await approvePairCode(approveInput.trim())
      setApproveMsg('已批准！终端将在 2 秒内自动完成配对与历史回溯。')
      setApproveInput('')
      setTimeout(onChanged, 2500)
    } catch (err: any) {
      setApproveMsg(err.message || '批准失败')
    }
  }

  const copyText = async (key: string, text: string) => {
    try {
      await navigator.clipboard.writeText(text)
      setCopiedKey(key)
      setTimeout(() => setCopiedKey(''), 1800)
    } catch {
      // ignore
    }
  }

  const handleRemove = async (id: string, name: string) => {
    if (!window.confirm(`确认移除设备「${name}」？（已汇总的历史统计数据将保留）`)) return
    await deleteDevice(id)
    onChanged()
  }

  return (
    <div className="modal-backdrop" onClick={onClose}>
      <div className="modal-panel" onClick={(e) => e.stopPropagation()}>
        <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: 16 }}>
          <div>
            <div style={{ fontSize: 17, fontWeight: 700 }}>设备接入与在线状态</div>
            <div style={{ fontSize: 12, color: 'var(--muted)', marginTop: 2 }}>
              仅单向推送脱敏 Token 统计，零远程连接、零代码上传
            </div>
          </div>
          <button className="action-btn" onClick={onClose}><X size={15} /></button>
        </div>

        {/* One-line installer generator */}
        <div style={{ background: '#0c101a', border: '1px solid var(--border)', borderRadius: 12, padding: 14, marginBottom: 16 }}>
          <div style={{ fontSize: 13.5, fontWeight: 600, marginBottom: 10, display: 'flex', alignItems: 'center', gap: 6 }}>
            <Terminal size={15} color="#60a5fa" />
            一键接入新设备（Windows / macOS / Linux 服务器）
          </div>
          <div style={{ display: 'flex', gap: 8, marginBottom: 10 }}>
            <input
              className="select-pill"
              style={{ flex: 1, maxWidth: 'none' }}
              placeholder="可选：设备备注名（如 MacBook-Pro、Ubuntu-Dev）"
              value={devName}
              onChange={(e) => setDevName(e.target.value)}
            />
            <button className="action-btn primary" onClick={handleGenerate} disabled={loading}>
              <Plus size={14} /> {loading ? '生成中...' : '生成安装命令'}
            </button>
          </div>

          {pairInfo && (
            <div style={{ display: 'flex', flexDirection: 'column', gap: 10, marginTop: 12 }}>
              <div style={{ fontSize: 12, color: '#93c5fd' }}>
                配对码: <strong>{pairInfo.code}</strong>（30 分钟有效，粘贴到对应终端回车即自动配对并常驻后台）
              </div>
              <div>
                <div style={{ fontSize: 11.5, color: 'var(--muted)', marginBottom: 4 }}>macOS / Linux 服务器 (Bash / Zsh):</div>
                <div className="code-box">
                  <span>{pairInfo.unix_cmd}</span>
                  <button className="action-btn" onClick={() => copyText('unix', pairInfo.unix_cmd)} style={{ padding: '4px 8px' }}>
                    {copiedKey === 'unix' ? <Check size={13} color="#34d399" /> : <Copy size={13} />}
                  </button>
                </div>
              </div>
              <div>
                <div style={{ fontSize: 11.5, color: 'var(--muted)', marginBottom: 4 }}>Windows (PowerShell):</div>
                <div className="code-box">
                  <span>{pairInfo.windows_cmd}</span>
                  <button className="action-btn" onClick={() => copyText('win', pairInfo.windows_cmd)} style={{ padding: '4px 8px' }}>
                    {copiedKey === 'win' ? <Check size={13} color="#34d399" /> : <Copy size={13} />}
                  </button>
                </div>
              </div>
            </div>
          )}

          {/* Alternative device-initiated approval */}
          <form onSubmit={handleApprove} style={{ display: 'flex', gap: 8, marginTop: 12, paddingTop: 12, borderTop: '1px solid var(--border)' }}>
            <input
              className="select-pill"
              style={{ flex: 1, maxWidth: 'none' }}
              placeholder="或者：输入终端显示的 6 位待确认配对码"
              value={approveInput}
              onChange={(e) => setApproveInput(e.target.value.toUpperCase())}
            />
            <button type="submit" className="action-btn">批准绑定</button>
          </form>
          {approveMsg && <div style={{ fontSize: 12, color: '#34d399', marginTop: 6 }}>{approveMsg}</div>}
        </div>

        {/* Connected device list */}
        <div style={{ fontSize: 13.5, fontWeight: 600, marginBottom: 10 }}>已绑定设备 ({devices.length})</div>
        <div style={{ display: 'flex', flexDirection: 'column', gap: 8 }}>
          {devices.map((d) => (
            <div key={d.id} style={{ background: '#0c101a', border: '1px solid var(--border)', borderRadius: 11, padding: '11px 14px', display: 'flex', justifyContent: 'space-between', alignItems: 'center', gap: 10 }}>
              <div style={{ minWidth: 0 }}>
                <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
                  <span className={d.online ? 'dot-online' : 'dot-offline'} />
                  {d.os === 'linux' ? <Server size={14} color="#94a3b8" /> : <Laptop size={14} color="#94a3b8" />}
                  <strong style={{ fontSize: 14 }}>{d.name}</strong>
                  <span className="tag">{d.os}/{d.arch}</span>
                </div>
                <div style={{ fontSize: 11.5, color: 'var(--muted)', marginTop: 4 }}>
                  最后同步: {formatRelativeTime(d.last_seen_at)} · 累计上报 {d.total_events.toLocaleString()} 条
                </div>
                {d.harnesses?.length > 0 && (
                  <div style={{ display: 'flex', flexWrap: 'wrap', gap: 4, marginTop: 6 }}>
                    {d.harnesses.map((h) => (
                      <span className="tag" key={h}>{h}</span>
                    ))}
                  </div>
                )}
              </div>
              <button className="action-btn" onClick={() => handleRemove(d.id, d.name)} style={{ color: '#f87171' }} title="解绑设备">
                <Trash2 size={14} />
              </button>
            </div>
          ))}
          {devices.length === 0 && (
            <div style={{ textAlign: 'center', padding: 24, color: 'var(--dim)', fontSize: 13 }}>
              暂无已绑定设备，点击上方「生成安装命令」即可 3 秒接入。
            </div>
          )}
        </div>
      </div>
    </div>
  )
}
