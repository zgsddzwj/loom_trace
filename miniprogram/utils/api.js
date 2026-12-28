function getServerUrl() {
  return (wx.getStorageSync('loom_server_url') || 'https://your-domain.com/loom').replace(/\/+$/, '')
}

function setServerUrl(url) {
  wx.setStorageSync('loom_server_url', (url || 'https://your-domain.com/loom').replace(/\/+$/, ''))
}

function getToken() {
  return wx.getStorageSync('loom_token') || ''
}

function setToken(tok) {
  if (tok) wx.setStorageSync('loom_token', tok)
  else wx.removeStorageSync('loom_token')
}

function request(path, options = {}) {
  return new Promise((resolve, reject) => {
    const token = getToken()
    const header = Object.assign({ 'Content-Type': 'application/json' }, options.header || {})
    if (token) {
      header.Authorization = `Bearer ${token}`
    }
    wx.request({
      url: `${getServerUrl()}/api/v1${path}`,
      method: options.method || 'GET',
      data: options.data,
      header,
      timeout: 20000,
      success(res) {
        if (res.statusCode === 401) {
          setToken('')
          reject(new Error('UNAUTHORIZED'))
          return
        }
        if (res.statusCode >= 200 && res.statusCode < 300) {
          resolve(res.data)
        } else {
          reject(new Error((res.data && res.data.error) || `HTTP ${res.statusCode}`))
        }
      },
      fail(err) {
        reject(new Error(err.errMsg || '网络请求失败'))
      },
    })
  })
}

function login(passcode) {
  return request('/auth/login', {
    method: 'POST',
    data: { passcode },
  }).then((res) => {
    setToken(res.token)
    return res.token
  })
}

function fetchDashboard(params = {}) {
  const parts = []
  const merged = Object.assign({ range: 'today', granularity: 'day', group_by: 'model', tz: 480 }, params)
  Object.keys(merged).forEach((k) => {
    const v = merged[k]
    if (v !== undefined && v !== null && v !== '') {
      parts.push(`${encodeURIComponent(k)}=${encodeURIComponent(String(v))}`)
    }
  })
  return request(`/dashboard?${parts.join('&')}`)
}

function createPairCode(name) {
  return request('/devices/pair/create', { method: 'POST', data: { name: name || '' } })
}

function approvePairCode(code) {
  return request('/devices/pair/approve', { method: 'POST', data: { code } })
}

function deleteDevice(id) {
  return request(`/devices/${encodeURIComponent(id)}`, { method: 'DELETE' })
}

function saveQuotaRule(rule) {
  return request('/quotas/rules', { method: 'POST', data: rule })
}

module.exports = {
  getServerUrl,
  setServerUrl,
  getToken,
  setToken,
  login,
  fetchDashboard,
  createPairCode,
  approvePairCode,
  deleteDevice,
  saveQuotaRule,
}
