# TeamoRouter Calendar — 项目交接 / 对话记录

> 用途：把本次对话与项目状态固化成一份记录，方便后续新会话快速「接上」。
> 更新日期：2026-12-15

---

## 1. 项目概况

- **名称**：TeamoRouter Calendar（桌面常驻小组件）
- **技术栈**：Go + GOUI `v0.8.0`，单 EXE，SQLite 读取用 `modernc.org/sqlite`
- **本地路径**：`E:\A.科研生活\04 opencode-home\teamorouter-calendar`
- **GitHub**：https://github.com/chaoshuangh-ui/teamorouter-calendar （公开，分支 `master`）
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

推送命令：`git push origin master`（PowerShell 会把进度写 stderr 显示成红色报错，实际推送成功，用 `git log`/`git status` 确认即可）。

---

## 2. 已实现功能（全部完成）

- **Token 用量看板**（原月历页已重构）：三服务（Codex / Antigravity / TeamoRouter）双层额度条与剩余比例着色；7/30 天堆叠点阵柱状图（像素对齐、含实时遥测补全当天 Antigravity token）；悬停居中 tooltip（自动贴边防溢出）；每日额度快照持久化（`quota_history.json`）；顶栏手动刷新按钮。
- **天气**：IP 自动定位（ipapi.co，fallback ipinfo.io）+ Open-Meteo；只显示时间/气候/湿度/温度；温度 1 位小数；时间显示实时时钟（每分钟跳），不受 30 分钟刷新间隔影响。
- **工作时间**：10 分钟鼠标/键盘无输入视为暂停，关机也暂停；每天结束保留前一天时长；一周趋势折线图 + 折线点时长小弹窗；按两小时一段，只显示 `sec>0` 的桶，旧无明细日期仍只显示总时长。
- **备忘录**：添加、打勾、删除；未完成任务顺延到第二天；输入用独立临时窗口保证中文输入法可用；长文本自动换行，行高随换行数增长，卡片与滚动区同步扩展。
- **窗口与稳定性**：无边框、透明、四角圆弧透明；header 拖动；锁定位置并持久化；桌面底层、不抢焦点、不置顶、无任务栏图标；开机自启与多尺寸 `app.ico` 图标；单实例互斥、Windows 系统代理兼容、HTTP nil 防护与 panic 捕获写入 `crash.log`。
- **缩放**：顶栏 `− / +` 或 `Ctrl+滚轮`，**整个窗口（含圆角外框）等比缩放**，点击百分比复位 100%；范围 70%–150%；持久化。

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
- 面板数据：`%APPDATA%\TeamoRouterCalendar\panel.json`
- 窗口设置：`%APPDATA%\TeamoRouterCalendar\settings.json`
- 每日额度快照：`%APPDATA%\TeamoRouterCalendar\quota_history.json`
- 崩溃日志：`E:\A.科研生活\04 opencode-home\teamorouter-calendar\crash.log`（与 EXE 同目录）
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
Set-Location "E:\A.科研生活\04 opencode-home\teamorouter-calendar"
go build -ldflags="-H=windowsgui" -o TeamoRouterCalendar.exe .
```

- `-H=windowsgui` → GUI 子系统，无控制台。校验：PE `Magic=523 Subsystem=2`。
- 测试：`go test ./...`、`go vet ./...`、`gofmt -w .`
- EXE 启动慢，约 45–55 秒；无任务栏图标，关闭用任务管理器结束 `TeamoRouterCalendar` 进程。
- 开机自启：启动文件夹 `TeamoRouter Calendar.lnk`；桌面也有同名快捷方式。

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
| `calendar.go` | 缩放核心、`Paint()`、命中检测、顶栏（含手动刷新与缩放按钮）、页面切换、`text()` / `textWrapped()` 文本绘制 |
| `dashboard.go` / `dashboard_quota.go` | Token 用量看板、7/30 天堆叠点阵图（像素对齐与居中 tooltip）、三服务双层额度条 |
| `service_usage.go` / `quota_history.go` | 三服务 token 用量汇总（含实时遥测快照）、每日额度快照持久化 |
| `panel.go` | 面板绘制 / 滚动 / 折线 tooltip / 两小时桶 / 滚轮缩放 / 备忘换行布局 |
| `panel_data.go` | 工作 tracker、天气（异步 worker / 失败快速重试）、额度状态 |
| `main.go` | 启动、单实例互斥、桌面挂载、刷新/退出生命周期、panic 恢复与 `crash.log` |
| `settings.go` | `settings.Zoom` 与原子保存 |
| `data.go` / `codex.go` / `antigravity.go` | 三服务额度 API（已加固 nil 防护与 Windows 系统代理支持） |
| `desktop.go` | `screenToParent` / `parentOf` / `WS_CHILD` / WorkerW / 空闲检测 |
| `memo.go` | 临时中文输入窗口 |
| `*_test.go` | 离线单元测试（`data_test` / `dashboard_test` / `quota_color_test` / `quota_history_test` / `refresh_test` / `service_usage_test`） |
| `app.ico` / `README.md` / `LICENSE` / `.gitignore` | 应用图标与仓库文档（中文 README，MIT，排除 exe 与临时文件） |
| `HANDOFF.md` | 本记录 |

---

## 7. 后续如何「接上」

1. 新会话里先读本文件（或直接说「读 HANDOFF.md」）。
2. 代码在 `E:\A.科研生活\04 opencode-home\teamorouter-calendar`，非 git 子模块，独立仓库。
3. 任何改动后：`gofmt -w .` → `go test ./...` → `go vet ./...` → 重建 EXE → 按第 5 节脚本回归 → `git add/commit/push`。
4. 若改窗口位置/缩放，注意同时更新 `settings.json`（无 BOM）并重启应用验证。
