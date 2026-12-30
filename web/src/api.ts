export type MetricMode = 'total' | 'input' | 'output' | 'cache' | 'reasoning' | 'cost'
export type Granularity = 'hour' | 'day' | 'week' | 'month'
export type RangeMode = 'today' | 'yesterday' | '24h' | '7d' | '30d' | '90d' | '1y' | 'all' | 'custom'
export type GroupByMode = 'model' | 'harness' | 'device' | 'provider'

export interface FilterOption {
  value: string
  label: string
}

export interface DeviceInfo {
  id: string
  name: string
  hostname: string
  os: string
  arch: string
  harnesses: string[]
  agent_version: string
  last_seen_at: number
  last_sync_events: number
  total_events: number
  created_at: number
  online: boolean
}

export interface QuotaSnapshot {
  id?: string
  device_id?: string
  provider: string
  group_label: string
  plan_badge: string
  short_label: string
  short_used_pct: number
  short_reset_at?: number
  long_label: string
  long_used_pct: number
  long_reset_at?: number
  source: string
  updated_at: number
}

export interface QuotaRule {
  id?: string
  title: string
  harness_filter: string
  model_filter: string
  plan_badge: string
  short_window_hours: number
  short_token_limit: number
  long_window_hours: number
  long_token_limit: number
  enabled: boolean
}

export interface DashboardData {
  range_start: string
  range_end: string
  today_tokens: number
  today_requests: number
  filter_options: {
    devices: FilterOption[]
    harnesses: FilterOption[]
    models: FilterOption[]
    min_date: string
    max_date: string
  }
  kpis: {
    total_tokens: number
    input_tokens: number
    uncached_input_tokens: number
    cache_read_tokens: number
    cache_write_tokens: number
    output_tokens: number
    reasoning_tokens: number
    cache_hit_rate: number
    active_days: number
    span_days: number
    active_hours: number
    peak_day: { date: string; tokens: number }
    peak_hour: { hour_label: string; tokens: number }
    request_count: number
    tool_calls: number
    mcp_calls: number
    distinct_mcp_tools: number
    distinct_tools: number
    est_cost_usd: number
    daily_avg_tokens: number
  }
  trend_series: {
    buckets: string[]
    series: Array<{
      name: string
      key: string
      total: number
      data_total: number[]
      data_input: number[]
      data_output: number[]
      data_cache: number[]
      data_reasoning: number[]
      data_cost: number[]
    }>
  }
  breakdown: Array<{
    key: string
    label: string
    total_tokens: number
    input_tokens: number
    output_tokens: number
    cache_read_tokens: number
    reasoning_tokens: number
    cache_hit_rate: number
    request_count: number
    tool_calls: number
    mcp_calls: number
    cost_usd: number
    share_pct: number
  }>
  daily_io_cache: Array<{
    date: string
    input_tokens: number
    output_tokens: number
    cache_read_tokens: number
    cache_hit_rate: number
  }>
  calendar_heatmap: Array<{
    date: string
    total_tokens: number
    request_count: number
  }>
  hourly_profile: {
    target_date: string
    mode?: 'day' | 'rolling_24h'
    is_today: boolean
    current_hour: number
    hours: Array<{
      hour: number
      date?: string
      label?: string
      tokens: number
      requests: number
      avg_30d_tokens: number
    }>
    summary: {
      busiest_hour: number
      busiest_date?: string
      busiest_tokens: number
      active_hours_count: number
      elapsed_hours: number
      avg_per_active_hour: number
      req_per_active_hour: number
      above_30d_avg_count: number
      total_day_tokens: number
      total_day_requests: number
    }
  }
  top_tools: Array<{
    tool_name: string
    is_mcp: boolean
    call_count: number
    harness: string
  }>
  quotas: QuotaSnapshot[]
  devices: DeviceInfo[]
  synced_at: number
}

const TOKEN_KEY = 'loom_trace_token'

export function getStoredToken(): string {
  return localStorage.getItem(TOKEN_KEY) || ''
}

export function setStoredToken(tok: string) {
  if (tok) localStorage.setItem(TOKEN_KEY, tok)
  else localStorage.removeItem(TOKEN_KEY)
}

async function apiFetch<T>(path: string, init?: RequestInit): Promise<T> {
  const token = getStoredToken()
  const headers: Record<string, string> = {
    'Content-Type': 'application/json',
    ...(init?.headers as Record<string, string> | undefined),
  }
  if (token) {
    headers['Authorization'] = `Bearer ${token}`
  }
  const resp = await fetch(`./api/v1${path}`, { ...init, headers })
  if (resp.status === 401) {
    setStoredToken('')
    throw new Error('UNAUTHORIZED')
  }
  const data = await resp.json()
  if (!resp.ok) {
    throw new Error(data.error || `HTTP ${resp.status}`)
  }
  return data as T
}

export async function loginWithPasscode(passcode: string): Promise<string> {
  const resp = await fetch('./api/v1/auth/login', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ passcode }),
  })
  const data = await resp.json()
  if (!resp.ok) throw new Error(data.error || '认证失败')
  setStoredToken(data.token)
  return data.token
}

export async function fetchDashboard(params: {
  range: RangeMode
  start?: string
  end?: string
  granularity: Granularity
  group_by: GroupByMode
  devices?: string[]
  harnesses?: string[]
  models?: string[]
  drill_date?: string
}): Promise<DashboardData> {
  const sp = new URLSearchParams()
  sp.set('range', params.range)
  sp.set('granularity', params.granularity)
  sp.set('group_by', params.group_by)
  sp.set('tz', String(-new Date().getTimezoneOffset()))
  if (params.range === 'custom' && params.start && params.end) {
    sp.set('start', params.start)
    sp.set('end', params.end)
  }
  if (params.devices?.length) sp.set('devices', params.devices.join(','))
  if (params.harnesses?.length) sp.set('harnesses', params.harnesses.join(','))
  if (params.models?.length) sp.set('models', params.models.join(','))
  if (params.drill_date) sp.set('drill_date', params.drill_date)
  return apiFetch<DashboardData>(`/dashboard?${sp.toString()}`)
}

export async function createPairCode(name?: string) {
  return apiFetch<{
    code: string
    expires_at: number
    unix_cmd: string
    windows_cmd: string
    server_url: string
  }>('/devices/pair/create', {
    method: 'POST',
    body: JSON.stringify({ name: name || '' }),
  })
}

export async function approvePairCode(code: string) {
  return apiFetch<{ ok: boolean }>('/devices/pair/approve', {
    method: 'POST',
    body: JSON.stringify({ code }),
  })
}

export async function deleteDevice(id: string) {
  return apiFetch<{ ok: boolean }>(`/devices/${encodeURIComponent(id)}`, { method: 'DELETE' })
}

export async function listQuotaRules() {
  return apiFetch<{ rules: QuotaRule[] }>('/quotas/rules')
}

export async function saveQuotaRule(rule: QuotaRule) {
  return apiFetch<QuotaRule>('/quotas/rules', {
    method: 'POST',
    body: JSON.stringify(rule),
  })
}

export async function deleteQuotaRule(id: string) {
  return apiFetch<{ ok: boolean }>(`/quotas/rules/${encodeURIComponent(id)}`, { method: 'DELETE' })
}
