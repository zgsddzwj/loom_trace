App({
  globalData: {
    defaultServerUrl: 'https://your-domain.com/loom',
  },
  onLaunch() {
    const savedUrl = wx.getStorageSync('loom_server_url')
    if (!savedUrl) {
      wx.setStorageSync('loom_server_url', this.globalData.defaultServerUrl)
    }
  },
})
