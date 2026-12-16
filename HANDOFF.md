# AgentCalendar — 项目交接 / 对话记录

> 用途：把本次对话与项目状态固化成一份记录，方便后续新会话快速「接上」。
> 更新日期：2026-12-16

---

## 1. 项目概况

- **名称**：AgentCalendar（桌面常驻小组件，原名 TeamoRouter Calendar）
- **技术栈**：Go + GOUI `v0.8.0`，单 EXE，SQLite 读取用 `modernc.org/sqlite`
- **本地路径**：`E:\A.科研生活\04 opencode-home\AgentCalendar`
- **GitHub**：https://github.com/chaoshuangh-ui/AgentCalendar （公开，分支 `master`）
- **git 身份**：`chaoshuangh-ui` / `chaoshuangh-ui@users.noreply.github.com`
- **gh CLI**：不在 PATH，但实际安装在 `C:\Program Files\GitHub CLI\gh.exe`，已登录 `chaoshuangh-ui`（keyring，token scopes: repo/workflow/gist/read:org）

### Git 提交历史（节选/近期主线）
- `aa6ea69` Initial commit: TeamoRouter desktop calendar widget
- `8459d61` Fix white corners: erase theme window background before drawing rounded card
- `d747a22` Add HANDOFF.md: project state and conversation record for continuation
- `cad24e3` / `3c323ca` Wrap long memo text and grow todo rows to fit
- `8373b5b` / `b44eb2b` Fix weather responsiveness: async fetch, fast retry, live clock
- `338f0ec` Add app icon (multi-size ICO) for desktop shortcut
- `25b63b7` / `51eae92` / `1a3b63d` 三服务剩余额度着色、每日额度快照（`quota_history.json`）
- `e010436` ~ `46a9fb6`（11-30）月历页重构为 Token 用量看板：三服务双层额度条、7/30 天堆叠点阵图（含 Codex & Antigravity token 用量）、顶栏手动刷新按钮、tooltip 布局与点击分发修复
- `e503132`（12-01）Fill today's Antigravity tokens from live telemetry snapshot
- `395a84d`（12-07）Fix Codex quota refresh behind Windows system proxy
- `4564856`（12-07）Harden refresh against crashes and duplicate launches（HTTP nil 响应保护、goroutine panic recover + `crash.log`、单实例互斥、越界坐标钳制）
- `e2c196d`（12-14）Fix PNL card spacing under section titles
- `1e2610a`（12-15）Align dashboard chart dot columns and center hover tooltip
- `a6587e7`（12-15）Read Windows system proxy on demand instead of caching once
- `0df2ab1` / `9b03c28`（12-15）项目全面更名与迁移为 `AgentCalendar`（模块、标题、EXE、数据目录、本地路径、GitHub 仓库与快捷方式）
- `84d11e0`（12-15）Unify TeamoRouter chart dot color to cool indigo-violet palette
- `a8bbd15`（12-15）Keep panel todo input box and empty todo card inside window bounds
- `19b8fa4`（12-15）Add daily work goal, sedentary reminder, DDL countdowns, and mini pill bar mode
- `408c930` / `a696f53`（12-15）Add amber-gold breathing Rhodes Island background watermark and translucent cards
- `dc8c32e`（12-15）Fit header brand title cleanly left of tabs and align header row
- `0159757` / `d425c53`（12-15）Keep collapsed mini pill bar always-on-top while expanded mode stays on desktop
- `f9ae59c`（12-15）Add cartoon AI mascots and auto-detected active agent quota to mini bar
- `8b8d0ae`（12-15）Preserve daily quota snapshot on transient failures, format codex.go, and update docs
- `d39a11d` / `698f9af` / `e10b09a`（12-15~16）卡通小人四帧跑步动画、精确小数额度、多 Agent 独立活跃检测（修复 Codex 旧会话漏检与空闲 WAL 误判，90s 活跃窗口）
- `886d98f` / `8359983` / `fc2df1f` / `44f91bd`（12-16）迷你胶囊条升级为 `416×78` 大号图标/字体排版 + 今日天气装扮（下雪红围巾/晴天墨镜/下雨小伞/多云白云）+ 空白处天气图标
- `6ae38c1` / `952722f` / `7b6bded`（12-16）全界面切换为清透白蓝主题 + 电光钴蓝罗德岛呼吸水印 + 排版细节对齐修正

推送命令：`git push origin master`（PowerShell 会把进度写 stderr 显示成红色报错，实际推送成功，用 `git log`/`git status` 确认即可）。

---

## 2. 已实现功能（全部完成）

- **Token 用量看板（`API` 页）**：三服务（Codex / Antigravity / TeamoRouter）双层额度条（配专属矢量卡通 AI 形象与情绪表情）及剩余比例着色；7/30 天冷色系统一配色的像素对齐堆叠点阵图；悬停居中 tooltip；每日额度快照防归零合并持久化（`quota_history.json`）；顶栏手动刷新按钮。
- **天气**：IP 自动定位（ipapi.co，fallback ipinfo.io）+ Open-Meteo；只显示时间/气候/湿度/温度；温度 1 位小数；时间显示实时时钟（每分钟跳），不受 30 分钟刷新间隔影响。
- **工作时间 + 目标与久坐提醒**：10 分钟无输入/关机暂停；每日工时目标进度条（默认 7h，点击标题右侧在 `4h–10h` 间循环切换）与连续达标天数；连续活跃满 90 分钟时胶囊温柔变为暖色 `久坐 XXm`（点击重置，离开 3 分钟自动清零）；一周趋势折线图与两小时桶详情弹窗。
- **DDL / 里程碑倒计时**：位于 `PNL` 页 `WORK TIME` 与 `TODO` 之间，支持通过独立中文输入窗添加（`标题 2026-12-30` / `12-30` / `1月28日`），自动按最近日期排序并按紧急度着色，动态撑开且与下方 `TODO` 无缝联动。
- **备忘录**：添加、打勾、删除；未完成任务顺延到第二天；独立中文输入窗；长文本自动换行，卡片与滚动区同步扩展；底部输入框严格收在卡片底边内。
- **一键折叠“迷你胶囊条”模式**：顶栏折叠圆钮一键收缩为 `400×52` **置顶悬浮胶囊条**（`HWND_TOPMOST`、不抢焦点、无任务栏图标），展示状态点光晕 + 实时时钟 + 今日工时与迷你进度条 + 最近 DDL + **自动识别当前活跃 Agent 的卡通头像与具体剩余额度**（点击头像可手动轮换三服务）；展开后自动落回 `WorkerW` 桌面底层。
- **琥珀金罗德岛呼吸背景**：内嵌 `assets/rhodes_bg.png` 并预烘焙 12 档琥珀金水印帧，4.8 秒余弦呼吸驱动中心光晕、水印透明度与外框微光，搭配半透明深色磨砂内卡。
- **窗口、代理与稳定性**：无边框、四角透明、锁定/缩放（70%–150%）持久化；单实例互斥、Windows 系统代理按需实时读取（开机早于代理启动也能自动恢复）、HTTP nil 防护与 panic 捕获写入 `crash.log`。

---

## 3. 关键架构与决策

- **设计空间** `winW,winH = 400,520`；窗口 `Size(320,416)`；基础 `shrink=0.8`；DPI-aware 下物理窗口 `400x520`（本机 design 坐标 == 物理像素）。
- **整体缩放**：`setZoom()` 调 `winapi.SetWindowPos` 改变物理 HWND 尺寸；`scaleK = Rect().Width / winW` 自动含缩放，绘制与命中共用同一变换；启动时按保存的 zoom 设置初始尺寸。100% 保持原外观。
- **桌面挂载**：窗口设为 `WS_CHILD` 后挂到 `WorkerW`；启动延迟重试 + 每分钟重挂检测（`screenToParent` 做屏幕→父窗口坐标转换）。
- **面板滚动**：天气/工作/任务为连续内容面，在 `panelContentTop=100` 到 `panelContentBottom=498` 可视带内裁剪滚动；顶栏/输入栏固定（在缩放后的画布内）。
- **工作桶**：固定 12 个两小时桶（`bucketHours=2`, `bucketCount=12`）；旧 `segments` 已迁移为 `buckets`。
- **四角透明**（最近修复）：窗口是 `WindowChromeNone`，GOUI 自带 `clearRoundCorners` 只对 integrated chrome 生效，所以主题会把不透明 `#F6F6F8` 铺满客户区，圆角外留下白色楔形。修复：在 `Paint()` 开头用 `p.ClearPath(...)` 把整个客户区擦成透明，再画圆角卡片。
- **备忘换行**（最近修复）：TextLayout 默认 `WrapNone`，长文本会横向溢出。`textWrapped()` 用 `WrapWordChar` 换行；`todoTextLineCount()` 用 `MeasureMetrics()` 测行数；`computeTodoRows()` 统一算出每条的顶部/高度，卡片高度、滚动范围、滚动条、命中检测共用同一套布局（`todoRowLayout`）。中文无空格也能断行。
- **天气刷新**（最近修复）：HTTP 请求原先直接在 1 秒 tracker 循环里跑，慢请求会卡住计时和重绘；失败后仍把 `weatherAt` 刷成当前时间，导致要等 30 分钟才重试。现在改为独立 `weatherWorker` goroutine + 缓冲 `weatherReq` 触发；成功 30 分钟后再取，失败 1 分钟后重试（`weatherOK` 区分）。`paintWeather` 显示 `time.Now()` 实时时钟而非抓取时刻，所以面板每秒重绘时时间会跳。

### 配置 / 数据位置
- API Key 只从 `C:\Users\32517\.config\opencode\.secrets\teamorouter-key` 读取，不写配置、不明文打印。
- 面板数据：`%APPDATA%\AgentCalendar\panel.json`
- 窗口设置：`%APPDATA%\AgentCalendar\settings.json`
- 每日额度快照：`%APPDATA%\AgentCalendar\quota_history.json`
- 崩溃日志：`E:\A.科研生活\04 opencode-home\AgentCalendar\crash.log`（与 EXE 同目录）
- 当前 settings（100%）：`{"locked":true,"x":2018,"y":0,"zoom":1}`
- **写 settings.json 必须用无 BOM 的 UTF-8**，否则 Go 解析失败并重置位置：
  ```powershell
  [System.IO.File]::WriteAllText($path, '{"locked":true,"x":2018,"y":-2}', (New-Object System.Text.UTF8Encoding($false)))
  ```
  不要用 `Set-Content -Encoding UTF8`（会带 BOM）。

### 已废弃、勿复用
`GOUI_PLAT_SCALE`、`SetWindowRgn`、`HWND_TOPMOST`、`shrink / p.PixelScale()`、agentapi/sidecar 执行链、`TRC_DEBUG` / `trc_*.txt` 等调试埋点。

---

## 4. 构建与校验

```powershell
$env:PATH="C:\Users\32517\Go\bin;$env:PATH"
$env:GOPROXY="https://goproxy.cn"
$env:GOSUMDB="off"
Set-Location "E:\A.科研生活\04 opencode-home\AgentCalendar"
go build -ldflags="-H=windowsgui" -o AgentCalendar.exe .
```

- `-H=windowsgui` → GUI 子系统，无控制台。校验：PE `Magic=523 Subsystem=2`。
- 测试：`go test ./...`、`go vet ./...`、`gofmt -w .`
- EXE 启动慢，约 45–55 秒；无任务栏图标，关闭用任务管理器结束 `AgentCalendar` 进程。
- 开机自启：启动文件夹 `AgentCalendar.lnk`。

---

## 5. 回归脚本（临时目录）

目录：`C:\Users\32517\AppData\Local\Temp\opencode\`

| 脚本 | 用途 |
|---|---|
| `trc_verify2.ps1` | 按 PID 找窗口并截图（推荐，兼容桌面子窗口） |
| `trc_click.ps1` | 按 design 坐标点击并截图 |
| `trc_click_slow.ps1` | 点击后等待 1800ms 再截图 |
| `trc_ctrlwheel.ps1` | 发送 Ctrl+滚轮 |
| `trc_wheel.ps1` / `trc_wheelcheck.ps1` | 面板滚动 |
| `trc_diff.ps1` | 两图区域像素差 |
| `trc_tipcheck.ps1` / `trc_bucketcheck.ps1` | tooltip / 两小时桶 |
| `trc_corner_once.ps1` / `trc_corner_full.ps1` | 四角与整窗白色像素检查 |

**所有截图/点击脚本必须先** `SetProcessDpiAwarenessContext(-4)`，否则物理坐标会被误判为 design 坐标。

缩放对照实测：100% → `400x520`，90% → `360x468`，70% → `280x364`，120% → `480x624`。四角白色修复后：100% 与 90% 下窗口内 `F6F6F8` 像素数均为 0，四角显示壁纸色。

---

## 6. 文件清单

| 文件 | 说明 |
|---|---|
| `calendar.go` | 缩放核心、`Paint()`、命中检测、顶栏（含折叠/刷新/缩放/锁）、迷你胶囊条绘制、页面切换、`text()` / `textWrapped()` |
| `background.go` / `assets/rhodes_bg.png` | 内嵌罗德岛透明水印、12 档琥珀金预烘焙呼吸帧、中心光晕与外框呼吸色 |
| `mascots.go` | 三服务矢量卡通 AI 形象（带额度情绪表情）、本地文件活跃 Agent 自动检测、具体剩余额度摘要 |
| `dashboard.go` / `dashboard_quota.go` | Token 用量看板、7/30 天冷色系统一点阵图、三服务双层额度条（含卡通头像） |
| `service_usage.go` / `quota_history.go` | 三服务 token 用量汇总（含实时遥测快照）、每日额度快照合并持久化（防失败归零） |
| `panel.go` | 面板绘制 / 滚动 / 工时目标进度条与久坐胶囊 / 动态 DDL 卡片 / 折线 tooltip / 备忘换行布局 |
| `panel_data.go` | 工作 tracker（含 90 分钟久坐计时与 3 分钟自动清零）、工时目标/DDL 持久化、异步天气 worker |
| `main.go` | 启动、单实例互斥、桌面/置顶切层、呼吸重绘循环、刷新/退出生命周期、panic 恢复与 `crash.log` |
| `settings.go` | `settings.Zoom` / `settings.Mini` 与原子保存 |
| `data.go` / `codex.go` / `antigravity.go` | 三服务额度 API（已加固 nil 防护与按需实时读取 Windows 系统代理） |
| `desktop.go` | `applyWindowLayer`（`WorkerW` 桌面层 ↔ `HWND_TOPMOST` 胶囊置顶层）、坐标转换、空闲检测 |
| `memo.go` | 独立中文输入窗口（双模式：添加 TODO / 添加 DDL） |
| `*_test.go` | 离线单元测试（`background` / `data` / `dashboard` / `mascots` / `panel` / `quota_color` / `quota_history` / `refresh` / `service_usage`） |
| `app.ico` / `README.md` / `LICENSE` / `.gitignore` | 应用图标与仓库文档（中文 README，MIT，排除 exe 与临时文件） |
| `HANDOFF.md` | 本记录 |

---

## 7. 后续如何「接上」

1. 新会话里先读本文件（或直接说「读 HANDOFF.md」）。
2. 代码在 `E:\A.科研生活\04 opencode-home\AgentCalendar`，非 git 子模块，独立仓库。
3. 任何改动后：`gofmt -w .` → `go test ./...` → `go vet ./...` → 重建 EXE → 按第 5 节脚本回归 → `git add/commit/push`。
4. 若改窗口位置/缩放，注意同时更新 `settings.json`（无 BOM）并重启应用验证。
