# LoomTrace

> 轻量级、纯统计、跨平台的 **AI Coding Harness 用量与套餐限额监控平台**（单二进制 Go 服务端 + 零依赖三端采集器 + 深色 Web 大盘 + 微信小程序）。

---

## ✨ 为什么做 LoomTrace？

当你同时在 **Windows 电脑、MacBook、Linux 远程开发机** 上交替使用 **Google Antigravity、Claude Code、OpenAI Codex、OpenCode、OpenClaw、智谱 ZCode、Kimi Code、Qwen Code、Cursor、Cline** 等工具时，很难统一回答这些问题：
- 今天 / 本周 / 今年总共消耗了多少 Token？输入、输出、推理、Prompt Cache 命中率分别怎么样？
- 哪个模型（如 `GLM-5.3`、`DeepSeek`、`Gemini`、`Claude`、`GPT`）或哪个 Harness 工具最费额度？
- 当前各订阅套餐的 **5 小时 / 7 天滚动额度** 用了多少？每小时活跃峰值在几点？

**LoomTrace 的设计原则**：
- **纯统计、零远程控制**：采集端**不监听任何端口、不接受任何远程指令**，只读解析本地会话日志，仅将脱敏后的数值指标（时间、设备、Harness、模型、Token 明细、MCP/工具调用次数）经 Gzip 压缩单向推送到你的私有服务端；**绝不上传代码、Prompt 原文或 API 密钥**。
- **不劫持流量、通吃订阅制与 API 制**：无需修改各工具的 `BASE_URL` 走代理网关，既支持官方原生订阅登录（Antigravity / Codex / Claude / Cursor），也支持挂载国产 Coding Plan（智谱 GLM / DeepSeek / Kimi / Qwen / 豆包）。
- **极致省内存自托管**：服务端采用 **Go 原生静态单二进制 + 内嵌 SQLite (WAL 模式) + 内嵌静态 Web 前端**，无需 MySQL / Redis / Node / Python 运行时，常驻内存仅约 **20 ~ 30 MB**，低配 VPS 轻松托管。
- **一次认证、三端一行命令接入**：新设备执行 1 行命令即可自动下载零依赖二进制、完成配对、全量回溯历史记录并注册开机后台静默同步（每 60 秒增量扫描，空闲几乎 0% CPU，每月流量 < 10 MB）。

---

## 🏗 系统架构

```text
[Windows 主力机]        [macOS 笔记本]        [Linux 开发服务器]
  loom-agent.exe          loom-agent              loom-agent
 (无窗口后台自启)        (LaunchAgent 后台)     (systemd 后台, ~13MB)
        \                     |                       /
         \--- 单向 HTTPS POST (Gzip 脱敏指标) -------/
                              v
              Nginx / Caddy HTTPS 反向代理 (/loom/)
                              |
                   127.0.0.1:8084 (loom-server)
       [Go 单二进制 | 常驻 ~25MB 内存 | 内嵌 SQLite WAL 预聚合库]
                /                             \
               v                               v
     [电脑/手机 Web 深色大盘]              [原生微信小程序]
   (内嵌 SPA · 30s 静默自动刷新)       (Canvas 2D 图表 · 随身看板)
```

---

## 🔌 支持的国内外 Harness 清单

采集器会自动探测当前设备已安装的 AI 编码工具（支持通过环境变量覆盖默认路径）：

| 类别 | Harness | 默认本地只读数据源 | 采集指标 |
| :--- | :--- | :--- | :--- |
| **国外主流** | **Google Antigravity** | `~/.gemini/antigravity/brain/*/.system_generated/logs/transcript.jsonl` + `agy usage --json` | 输入/输出/缓存命中、模型、MCP & 工具调用 + CLI 配额探测 |
| **国外主流** | **Claude Code** *(含国产模型挂载)* | `~/.claude/projects/**/*.jsonl`、`~/.config/claude/projects/**/*.jsonl` | 输入/输出/缓存读写、真实模型归因（含 GLM/Kimi/DeepSeek）、`mcp__*` 工具统计 |
| **国外主流** | **OpenAI Codex** | `~/.codex/sessions/**/*.jsonl`、`~/.codex/archived_sessions/**/*.jsonl` | 增量输入/缓存/输出/推理 Token + `rate_limits` 限额提取 |
| **国外主流** | **OpenCode** | `~/.local/share/opencode/opencode.db`（WAL 快照只读不锁库） | 输入/输出/推理/缓存、费用、工具调用 |
| **国外主流** | **Cline / Roo Code / Kilo Code** | VS Code / Cursor / Trae / Windsurf / Qoder / CodeBuddy 下 `globalStorage/*/tasks/*/ui_messages.json` | 输入/输出/缓存、费用、MCP 调用 |
| **国外主流** | **Cursor / Gemini CLI** | Cursor `globalStorage/state.vscdb`（`cursorDiskKV`）、`~/.gemini/tmp/*/chats/session-*.json` | 输入/输出/缓存/思考 Token |
| **国内主流** | **OpenClaw** | `~/.openclaw/agents/*/agent/openclaw-agent.sqlite`（兼容 `event_zstd`）及 `sessions/*.jsonl[.zst]` | 输入/输出/缓存/推理 Token、工具调用 |
| **国内主流** | **智谱 ZCode** | `~/.zcode/cli/db/db.sqlite`（`model_usage` / `tool_usage`）及 `rollout/model-io-*.jsonl` | 输入/输出/缓存/推理 Token、工具调用 |
| **国内主流** | **Kimi Code / Kimi CLI** | `~/.kimi/sessions/*/*/wire.jsonl`、`~/.kimi-code/sessions/**/wire.jsonl` | 输入/输出/缓存读写、工具调用 |
| **国内主流** | **Qwen Code** | `~/.qwen/usage/token-usage-*.jsonl`、`~/.qwen/projects/*/chats/*.jsonl` | `usageMetadata` 输入/输出/缓存/思考 Token |

> **严谨口径说明**：系统内部将 Token 统一拆解为 5 个正交不重叠维度（`未命中输入` / `缓存读取` / `缓存写入` / `常规输出` / `推理输出`），针对各家工具不同的统计口径做精确归一化，彻底杜绝重复计费或缓存命中率 > 100% 的问题；服务端采用事件级 `event_id` 幂等去重表，重复扫描绝不重复累加。

---

## 📊 核心功能一览

### Web 深色大盘（支持手机 PWA）
- **多维交叉筛选**：指标（总量 / 输入 / 输出 / 缓存命中 / 推理 / API 等价费用）× 粒度（按时 / 按日 / 按周 / 按月）× 时间范围（今天 / 7天 / 30天 / 90天 / 全部 / 自定义）× 设备 × Harness × 模型。
- **7 张核心 KPI 卡片**：总 Tokens、输入、输出、缓存命中率、有用量天数、单日峰值、MCP/工具调用。
- **五大联动图表**：
  1. 可拖动缩放（DataZoom）多维堆叠趋势柱状图（支持一键切换「按模型 / 按 Harness / 按设备」堆叠）；
  2. 联动环形占比图（点击扇区直接下钻筛选）；
  3. 全年 GitHub 风格每日用量日历热力图（点击任意日期下钻查看当日 24 小时分布）；
  4. 输入 / 输出 / 缓存命中率双轴趋势图；
  5. **24 小时用量分布图**（含当前时刻线 + 30 天同小时均值横线 + 最忙时段总结）。
- **套餐双环限额 & 活跃效率**：支持 `已用 / 剩余` 切换、自定义 5 小时 / 7 天 / 30 天配额规则。
- **无感自动刷新**：前台每 30 秒静默刷新，切到后台自动暂停（0 流量）。

### 原生微信小程序（`miniprogram/`）
- 零第三方重型框架依赖，纯原生 WXML + 高清 Canvas 2D 绘制双环配额、24 小时柱状图、占比环形图与 15 周热力图。
- 包含 **总览**、**多维分析**、**设备与配对** 三个 Tab，支持手机端一键生成或批准新设备配对码。

---

## 🚀 快速部署指南（自托管）

### 1. 本地构建（需 Go 1.24+ 与 Node.js 18+）

#### Windows 一键构建全平台产物
```powershell
.\scripts\build_all.ps1
```
构建完成后会在 `dist/` 下生成：
- `dist/loom-server-linux-amd64`（已内嵌前端静态页面）
- `dist/agents/loom-agent-{windows,darwin,linux}-{amd64,arm64}`（供服务端 `/dl/` 分发）

#### macOS / Linux 手动构建
```bash
# 1. 构建前端静态资源到 cmd/loom-server/web_dist
cd web && npm install && npm run build && cd ..
touch cmd/loom-server/web_dist/.keep

# 2. 编译服务端（Linux x86_64）
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o dist/loom-server-linux-amd64 ./cmd/loom-server

# 3. 按需交叉编译采集器（示例：Linux / macOS / Windows）
mkdir -p dist/agents
CGO_ENABLED=0 GOOS=linux   GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o dist/agents/loom-agent-linux-amd64 ./cmd/loom-agent
CGO_ENABLED=0 GOOS=linux   GOARCH=arm64 go build -trimpath -ldflags="-s -w" -o dist/agents/loom-agent-linux-arm64 ./cmd/loom-agent
CGO_ENABLED=0 GOOS=darwin  GOARCH=arm64 go build -trimpath -ldflags="-s -w" -o dist/agents/loom-agent-darwin-arm64 ./cmd/loom-agent
CGO_ENABLED=0 GOOS=darwin  GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o dist/agents/loom-agent-darwin-amd64 ./cmd/loom-agent
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o dist/agents/loom-agent-windows-amd64.exe ./cmd/loom-agent
```

### 2. 部署到 Linux 服务器（systemd + Nginx）

将 `dist/loom-server-linux-amd64` 和 `dist/agents/*` 上传到服务器 `/opt/loom_trace/`（或 `/home/ubuntu/apps/loom_trace/`）：

#### ① 创建环境变量文件 `loom.env`（建议 `chmod 600`）
```dotenv
LISTEN_ADDR=127.0.0.1:8084
DATA_DIR=/opt/loom_trace/data
AGENT_BIN_DIR=/opt/loom_trace/agents
PUBLIC_BASE_URL=https://your-domain.com/loom
ADMIN_PASSCODE=change-me-to-a-strong-passcode
GOMEMLIMIT=64MiB
```

| 环境变量 | 默认值 | 说明 |
| :--- | :--- | :--- |
| `LISTEN_ADDR` | `127.0.0.1:8084` | 服务端监听地址（建议仅绑本机，外层用 Nginx/Caddy 做 HTTPS） |
| `DATA_DIR` | `./data` | SQLite 数据库存放目录（`loom_trace.db`） |
| `AGENT_BIN_DIR` | `./agents` | 各平台 `loom-agent-*` 二进制存放目录，供一键安装脚本下载 |
| `PUBLIC_BASE_URL` | *(自动推断)* | 公网访问根地址（如 `https://your-domain.com/loom`），写入一键安装脚本 |
| `ADMIN_PASSCODE` | `loom2026` | **务必修改！** Web 与小程序登录口令 |
| `GOMEMLIMIT` | *(不限)* | 推荐 `64MiB`，在低内存服务器上把 RSS 稳控在 20~30 MB |

#### ② 配置 `systemd` 服务（`/etc/systemd/system/loom-trace.service`）
```ini
[Unit]
Description=LoomTrace AI Usage & Quota Monitoring Server
After=network-online.target

[Service]
Type=simple
User=ubuntu
WorkingDirectory=/opt/loom_trace
EnvironmentFile=/opt/loom_trace/loom.env
ExecStart=/opt/loom_trace/bin/loom-server
Restart=always
RestartSec=3
MemoryMax=96M

[Install]
WantedBy=multi-user.target
```
启动服务：
```bash
sudo systemctl daemon-reload && sudo systemctl enable --now loom-trace
curl -fsS http://127.0.0.1:8084/healthz
```

#### ③ 配置 Nginx 反向代理（子路径 `/loom/` 示例）
```nginx
location = /loom { return 301 /loom/; }
location /loom/ {
    rewrite ^/loom(/.*)$ $1 break;
    proxy_pass http://127.0.0.1:8084;
    proxy_http_version 1.1;
    proxy_set_header Host $host;
    proxy_set_header X-Real-IP $remote_addr;
    proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
    proxy_set_header X-Forwarded-Proto $scheme;
    proxy_set_header X-Forwarded-Prefix /loom;
    proxy_read_timeout 60s;
}
```

### 3. 接入你的设备（Windows / macOS / Linux）

1. 打开浏览器访问 `https://your-domain.com/loom/`，输入 `ADMIN_PASSCODE` 登录（也支持书签直达 `https://your-domain.com/loom/?key=<口令>`）。
2. 点击右上角 **「设备 +」 → 「生成安装命令」**，复制对应终端命令粘贴回车即可：
   - **macOS / Linux**：
     ```bash
     curl -fsSL https://your-domain.com/loom/install.sh | sh -s -- --pair <6位配对码>
     ```
   - **Windows (PowerShell)**：
     ```powershell
     $env:LOOM_PAIR='<6位配对码>'; irm https://your-domain.com/loom/install.ps1 | iex
     ```
3. 脚本会在几秒内自动完成：下载采集器 → 绑定设备 → 全量回溯本机历史用量 → 注册系统后台开机自启动服务。

### 4. 配置微信小程序

1. 将 `miniprogram/app.js` 和 `miniprogram/utils/api.js` 中的默认服务端地址改为你的域名（如 `https://your-domain.com/loom`）。
2. 使用 **微信开发者工具** 打开 `miniprogram/` 目录，在 `project.config.json` 中替换为你的小程序 `appid`。
3. 在微信公众平台 → 开发管理 → 服务器域名 → `request 合法域名` 添加 `https://your-domain.com`（需已完成 ICP 备案并配置正式 HTTPS 证书）。
4. 完整上架避坑指南与图标素材（`miniprogram/assets/icon-512.png`）参见 [miniprogram/LISTING_GUIDE.md](./miniprogram/LISTING_GUIDE.md)。

---

## 📂 目录结构

```text
loom_trace/
├── cmd/
│   ├── loom-server/          # 单二进制服务端入口（内嵌 Web SPA）
│   └── loom-agent/           # 跨平台零依赖采集器 CLI（pair/sync/daemon/install-service）
├── internal/
│   ├── model/                # 正交 Token 数据模型、模型名归一化与 API 等价单价表
│   ├── server/               # SQLite WAL 存储与幂等预聚合、多维统计查询、鉴权、安装脚本模板
│   └── collector/            # 增量游标、WAL 安全快照读、配额探测、三端后台服务注册与 10+ 解析器
├── web/                      # Vite + React + TypeScript + ECharts 深色响应式大盘
├── miniprogram/              # 原生微信小程序（Canvas 2D 图表 + 图标素材 + 上架指南）
└── scripts/                  # 本地一键交叉编译与部署脚本
```

---

## 🛠 本地开发与测试

```bash
# 运行 Go 后端单元测试（幂等入库、缓存命中率口径、模型名归一化）
go test -v ./...

# 启动本地 Web 开发服务器（自动代理 /api 到 127.0.0.1:8084）
cd web && npm install && npm run dev
```

## 📄 License

MIT
