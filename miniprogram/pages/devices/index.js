const api = require('../../utils/api')
const { formatRelative } = require('../../utils/format')

Page({
  data: {
    devices: [],
    newDeviceName: '',
    pairInfo: null,
    approveCode: '',
    serverUrl: api.getServerUrl(),
  },

  onShow() {
    this.setData({ serverUrl: api.getServerUrl() })
    if (api.getToken()) {
      this.loadDevices()
    }
  },

  onPullDownRefresh() {
    this.loadDevices().finally(() => wx.stopPullDownRefresh())
  },

  onNameInput(e) {
    this.setData({ newDeviceName: e.detail.value })
  },

  onApproveInput(e) {
    this.setData({ approveCode: (e.detail.value || '').toUpperCase() })
  },

  loadDevices() {
    return api
      .fetchDashboard({ range: 'today' })
      .then((res) => {
        const list = (res.devices || []).map((d) =>
          Object.assign({}, d, {
            lastSeenText: formatRelative(d.last_seen_at),
            harnesses: d.harnesses || [],
          })
        )
        this.setData({ devices: list })
      })
      .catch(() => {})
  },

  onCreatePair() {
    api
      .createPairCode((this.data.newDeviceName || '').trim())
      .then((info) => {
        this.setData({ pairInfo: info })
      })
      .catch((err) => {
        wx.showToast({ title: err.message || '生成失败', icon: 'none' })
      })
  },

  copyCmd(e) {
    const t = e.currentTarget.dataset.type
    const info = this.data.pairInfo
    if (!info) return
    const cmd = t === 'win' ? info.windows_cmd : info.unix_cmd
    wx.setClipboardData({
      data: cmd,
      success() {
        wx.showToast({ title: '已复制命令', icon: 'success' })
      },
    })
  },

  onApproveTap() {
    const code = (this.data.approveCode || '').trim()
    if (!code) return
    api
      .approvePairCode(code)
      .then(() => {
        wx.showToast({ title: '已批准绑定', icon: 'success' })
        this.setData({ approveCode: '' })
        setTimeout(() => this.loadDevices(), 2000)
      })
      .catch((err) => {
        wx.showToast({ title: err.message || '批准失败', icon: 'none' })
      })
  },

  onDeleteDevice(e) {
    const { id, name } = e.currentTarget.dataset
    wx.showModal({
      title: '解绑设备',
      content: `确定解绑「${name}」？（已上报的历史统计数据会保留）`,
      success: (res) => {
        if (res.confirm) {
          api.deleteDevice(id).then(() => this.loadDevices())
        }
      },
    })
  },

  onLogout() {
    api.setToken('')
    wx.switchTab({ url: '/pages/overview/index' })
  },
})
