# BinWatcher · 回收站看门人

<p align="center">
  <img src="assets/icon_preview.png" width="64" alt="BinWatcher icon" />
</p>

**BinWatcher** 是一款 Windows 托盘常驻的绿色小工具：实时盯着回收站的文件数量与总大小，
达到阈值弹系统通知提醒，一键清空回收站，无需打开回收站窗口。

专为「AI IDE 开发者」场景设计——用 Trae / Cursor 等 AI 工具做本地开发时，删除的文件
动辄几万个堆积在回收站，占用系统盘、清空极慢还卡资源管理器。BinWatcher 让你一眼掌握、
一键处理。

> 现有同类工具（minibin、SimpleBin 等）只监控**体积**，而 AI IDE 场景的痛点是海量**小文件数量**
> ——数量阈值提醒是 BinWatcher 的核心差异化能力。

## ✨ 功能

**已实现**

- 🟢 托盘常驻，绿色单文件（约 4.8 MB，空闲内存 ~16 MB）
- 📊 回收站文件数量与总大小实时监控（事件驱动 + 30s 兜底轮询）
- 🟡🔴 **三态图标**：琥珀盖（正常）→ 黄盖（≥50% 阈值预警）→ 红盖+感叹号（≥100% 告警）
- 🔔 **双阈值提醒**：数量（默认 5000 个）或大小（默认 1 GB）任一达标弹系统 Toast（含滞回防刷屏）
- 🗑️ 一键清空回收站（系统 API 静默清空 + 二次确认防误删）
- 🛡️ **桌面看守人（Q 版天兵）**：AI 手绘风小天兵常驻桌面回收站旁打盹，告警时敲门声 + 前台窗口微震 + 探身举牌提醒，单击直接清理（菜单可开关，默认关；config `guardian_size` 可调大小）
- 🌐 **中英双语界面**（跟随系统语言，config.json `lang` 字段可固定 zh/en）
- 💬 托盘 tooltip 与菜单首行实时显示状态

**开发中（Roadmap）**

- [x] ~~M2：文件系统事件监听（秒级响应）+ 数量/大小双阈值 + 系统 Toast 通知 + 三态图标~~
- [x] ~~M3：设置菜单（阈值自定义 / 开机自启 / 超阈值自动清空，默认关闭）+ 左键快捷清空 + 分盘明细 + 内存优化~~
- [x] ~~M4：GitHub Actions 自动构建 + Releases 下载 + 蜗牛工具箱下载中心 + 百度网盘镜像~~
- [x] ~~M4.1：exe 版本信息（PE 版本资源 + 文件图标 + 托盘「关于」菜单）~~
- [x] ~~M5：中英双语界面（跟随系统 + config.json 覆盖）~~
- [x] ~~M6：桌面看守人天兵（AI 形象 + 分层窗口演出 + 敲门声/震动/气泡）~~
- [ ] M7：Toast 带一键清空按钮（需协议注册 + 单实例框架）

## ⬇️ 下载

正式版通过 [GitHub Releases](https://github.com/woniu-code/BinWatcher/releases) 发布
（国内镜像见[蜗牛工具箱下载中心](https://woniutool.com/downloads/binwatcher)）。

## 🔨 从源码构建

环境要求：无需安装 Go，项目内置便携版工具链获取步骤如下。

1. 下载 [Go 便携版 zip](https://golang.google.cn/dl/)（如 `go1.27.4.windows-amd64.zip`）
2. 解压到项目目录，使最终路径为 `tools/_go/bin/go.exe`（下划线前缀目录会被 Go 模块扫描忽略）
3. 运行构建：

```powershell
powershell -NoProfile -ExecutionPolicy Bypass -File build.ps1
```

首次构建会自动安装 go-winres（生成 PE 版本资源与 exe 图标，装入项目内 `.gopath\bin`，不污染系统）。

产物：`dist/BinWatcher.exe`（单文件，直接双击运行，无安装、无注册表写入）。

## ⚙️ 工作原理

| 能力 | 实现 |
|---|---|
| 查询数量/大小 | Win32 `SHQueryRecycleBinW`，一次调用返回聚合值，微秒级 |
| 清空回收站 | Win32 `SHEmptyRecycleBinW`（静默模式），走系统 API 而非暴力删目录 |
| 托盘 UI | Go + [energye/systray](https://github.com/energye/systray) |
| 图标 | `assets/gen_icon.py`（Pillow）生成，`go:embed` 嵌入 |
| 版本信息 | `version.go` 为单一真相源，构建时 [go-winres](https://github.com/tc-hib/go-winres) 注入 PE 版本资源与 exe 图标 |

不写注册表、不驻留服务、不上传任何数据，完全本地运行。

## 📄 许可证

[MIT](LICENSE)
