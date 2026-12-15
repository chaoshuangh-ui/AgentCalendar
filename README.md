# AgentCalendar

一个常驻桌面的 Windows 小组件，用 GOUI 构建，把 **多服务 Token 用量看板（TeamoRouter / Codex / Antigravity）**、**天气**、**工作时间统计**和**备忘录**放在一个透明圆角窗口里。

## 功能

- **Token 用量看板（`API` 页）**：7/30 天三服务（TeamoRouter / Codex / Antigravity）堆叠点阵图、专属矢量卡通 AI 形象与双层额度条、悬停详情弹窗、每日额度快照持久化与手动刷新。
- **天气**：自动 IP 定位，显示实时时钟、天气、湿度和温度（1 位小数），数据来自 Open-Meteo。
- **工作时间 + 目标与久坐提醒**：10 分钟无输入或关机自动暂停；每日工时目标进度条（点击切换 `4h–10h`）与连续达标天数；连续活跃满 90 分钟温柔变色提醒休息；一周趋势折线图与两小时桶详情弹窗。
- **DDL / 里程碑倒计时**：支持中文输入添加目标日期（如 `论文截稿 12-30`），按最近日期排序并按紧急度着色。
- **备忘录**：添加、勾选、删除任务；未完成任务自动顺延到第二天；长文本自动换行。
- **一键折叠迷你胶囊条**：顶栏折叠为 `400×52` 置顶悬浮条（不抢焦点、无任务栏图标），自动识别当前活跃 AI 并显示其卡通形象、具体剩余额度、时钟、工时与最近 DDL；展开后自动回落桌面底层。
- **琥珀金罗德岛呼吸背景**：内嵌透明水印与 4.8 秒余弦呼吸光效，搭配半透明深色磨砂卡片。
- **窗口与缩放**：无边框、四角透明、可拖动/锁定位置；顶栏 `− / +` 或 `Ctrl + 滚轮` 70%–150% 等比缩放并持久化。

## 构建

需要 Go 1.21+ 和 Windows 环境。

```powershell
$env:PATH="C:\Users\32517\Go\bin;$env:PATH"
$env:GOPROXY="https://goproxy.cn"
$env:GOSUMDB="off"
go build -ldflags="-H=windowsgui" -o AgentCalendar.exe .
```

`-H=windowsgui` 用来生成 GUI 子系统程序，避免弹出控制台窗口。

测试：

```powershell
go test ./...
go vet ./...
```

## 配置

- **API Key**：只从本机文件读取，不写入仓库、不打印明文：
  ```
  C:\Users\32517\.config\opencode\.secrets\teamorouter-key
  ```
- **面板数据**：`%APPDATA%\AgentCalendar\panel.json`
- **窗口设置**：`%APPDATA%\AgentCalendar\settings.json`
- **额度快照**：`%APPDATA%\AgentCalendar\quota_history.json`

## 使用

- 顶栏 `API / PNL` 切换 Token 看板与日常面板页。
- 顶栏折叠圆钮一键切换 `400×52` 置顶迷你胶囊条与正常桌面模式；胶囊条中点击 AI 卡通头像可手动轮换查看三服务额度。
- `WORK TIME` 标题右侧点击可循环切换每日工时目标（`4h–10h`）；久坐满 90 分钟后点击暖色胶囊可重置提醒。
- `DEADLINES` 右上角 `+ 添加` 支持输入如 `论文截稿 12-30` 或 `2026-12-30`。
- 顶栏 `− / +` 缩放，点击中间百分比复位；锁图标开启/关闭位置锁定；`Ctrl + 滚轮` 缩放整个窗口。

## 许可证

MIT
