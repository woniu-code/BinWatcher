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

**已实现（M1）**

- 🟢 托盘常驻，绿色单文件（约 2.2 MB，内存占用 ~15 MB）
- 📊 每 10 秒自动刷新回收站文件数量与总大小（聚合查询，不枚举文件）
- 🗑️ 一键清空回收站（系统 API 静默清空 + 二次确认防误删）
- 💬 托盘 tooltip 与菜单首行实时显示状态

**开发中（Roadmap）**

- [ ] M2：文件系统事件监听（秒级响应）+ **数量/大小双阈值** + 系统 Toast 通知（通知上直接清空）+ 三态图标
- [ ] M3：设置菜单（阈值自定义 / 开机自启 / 超阈值自动清空，默认关闭）+ 分盘明细
- [ ] M4：GitHub Actions 自动构建 + Releases 下载 + 国内镜像

## ⬇️ 下载

正式安装包将在 M4 通过 [GitHub Releases](https://github.com/woniu-code/BinWatcher/releases) 发布，
并提供国内网盘镜像。当前可自行构建（见下文）。

## 🔨 从源码构建

环境要求：无需安装 Go，项目内置便携版工具链获取步骤如下。

1. 下载 [Go 便携版 zip](https://golang.google.cn/dl/)（如 `go1.27.4.windows-amd64.zip`）
2. 解压到项目目录，使最终路径为 `tools/go/bin/go.exe`
3. 运行构建：

```powershell
powershell -NoProfile -ExecutionPolicy Bypass -File build.ps1
```

产物：`dist/BinWatcher.exe`（单文件，直接双击运行，无安装、无注册表写入）。

## ⚙️ 工作原理

| 能力 | 实现 |
|---|---|
| 查询数量/大小 | Win32 `SHQueryRecycleBinW`，一次调用返回聚合值，微秒级 |
| 清空回收站 | Win32 `SHEmptyRecycleBinW`（静默模式），走系统 API 而非暴力删目录 |
| 托盘 UI | Go + [energye/systray](https://github.com/energye/systray) |
| 图标 | `assets/gen_icon.py`（Pillow）生成，`go:embed` 嵌入 |

不写注册表、不驻留服务、不上传任何数据，完全本地运行。

## 📄 许可证

[MIT](LICENSE)
