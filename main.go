//go:build windows

// main.go — BinWatcher：回收站看门人（M3）
// 托盘常驻 + 事件监听 + 双阈值三态提醒 + 一键清空 + config.json + 开机自启 + 自动清空
package main

import (
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime/debug"
	"strings"
	"time"

	"github.com/energye/systray"
)

// 全局配置与状态
var (
	cfg      Config
	curItems int64
	curSize  string
)

// 菜单项
var (
	statusItem    *systray.MenuItem            // 首行：回收站：N 个文件 / X MB（禁用态）
	detailItems   map[string]*systray.MenuItem // 分盘明细：盘符 -> 菜单行
	emptyItem     *systray.MenuItem            // 立即清空回收站...
	autoCleanItem *systray.MenuItem            // 自动清空 checkbox
	autoStartItem *systray.MenuItem            // 开机自启 checkbox
)

func main() {
	debug.SetGCPercent(20) // 低分配率工具收紧 GC，降低堆高水位（M3 内存优化）
	setupLogging()
	cfg = LoadConfig()
	initLang(cfg)
	log.Println("BinWatcher 启动, cfg:", cfg)
	systray.Run(onReady, onExit)
}

// setupLogging 日志同时写 exe 同目录 binwatcher.log（排障埋点；windowsgui 模式 stderr 不可见）
func setupLogging() {
	f, err := os.OpenFile(filepath.Join(exeDir(), "binwatcher.log"),
		os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		return
	}
	log.SetOutput(io.MultiWriter(os.Stderr, f))
	log.SetFlags(log.LstdFlags | log.Lmicroseconds)
}

func exeDir() string {
	exe, err := os.Executable()
	if err != nil {
		return "."
	}
	return filepath.Dir(exe)
}

func onReady() {
	systray.SetIcon(iconNormal)
	systray.SetTooltip(tr("app_tooltip"))

	statusItem = systray.AddMenuItem(tr("status_querying"), tr("status_hint"))
	statusItem.Disable()
	detailParent := systray.AddMenuItem(tr("detail_parent"), tr("detail_parent_hint"))
	detailItems = make(map[string]*systray.MenuItem)
	for _, drive := range fixedDrives() {
		item := detailParent.AddSubMenuItem(trf("detail_querying", strings.TrimSuffix(drive, "\\")), tr("detail_hint"))
		item.Disable()
		detailItems[drive] = item
	}
	systray.AddSeparator()
	emptyItem = systray.AddMenuItem(tr("menu_empty"), tr("menu_empty_hint"))
	systray.AddSeparator()
	autoCleanItem = systray.AddMenuItemCheckbox(
		tr("menu_auto_clean"), tr("menu_auto_clean_hint"), cfg.AutoClean)
	autoStartItem = systray.AddMenuItemCheckbox(tr("menu_autostart"), tr("menu_autostart_hint"), IsAutoStartOn())
	openConfigItem := systray.AddMenuItem(tr("menu_open_config"), tr("menu_open_config_hint"))
	systray.AddSeparator()
	aboutItem := systray.AddMenuItem(trf("menu_about", appVersion), tr("menu_about_hint"))
	quitItem := systray.AddMenuItem(tr("menu_quit"), tr("menu_quit_hint"))

	// 左键单击 = 快捷清空入口（右键默认弹菜单，不受影响）
	systray.SetOnClick(func(_ systray.IMenu) { promptClear() })
	emptyItem.Click(promptClear)

	// checkbox 切换
	autoCleanItem.Click(func() {
		cfg.AutoClean = !cfg.AutoClean
		setChecked(autoCleanItem, cfg.AutoClean)
		if err := SaveConfig(cfg); err != nil {
			log.Println("保存配置失败:", err)
		}
	})
	autoStartItem.Click(func() {
		if err := SetAutoStart(!IsAutoStartOn()); err != nil {
			log.Println("设置开机自启失败:", err)
		}
		setChecked(autoStartItem, IsAutoStartOn())
	})
	openConfigItem.Click(func() {
		if err := exec.Command("notepad.exe", configPath()).Start(); err != nil {
			log.Println("打开配置失败:", err)
		}
	})
	aboutItem.Click(openRepo)
	quitItem.Click(systray.Quit)

	RunMonitor(applyUpdate)
}

// promptClear 二次确认后清空（左键单击与菜单共用）
func promptClear() {
	if curItems == 0 {
		return // 空回收站无需动作
	}
	confirmed, err := ConfirmAndEmpty(curItems, curSize)
	if err != nil {
		log.Println("清空失败:", err)
	}
	if confirmed || err == nil {
		refreshAndReport(applyUpdate)
	}
}

// setChecked 安全设置 checkbox 状态
func setChecked(item *systray.MenuItem, checked bool) {
	if checked {
		item.Check()
	} else {
		item.Uncheck()
	}
}

// applyUpdate 监控结果 → UI（三态图标 / 状态行 / 分盘明细 / 通知 / 自动清空调度）
var prevLevel = LevelNormal

func applyUpdate(items int64, size int64, level Level, fire bool) {
	curItems, curSize = items, FormatBytes(size)
	statusItem.SetTitle(trf("status_line", curItems, curSize))
	systray.SetIcon(iconFor(level))
	systray.SetTooltip(trf("tooltip_status", curItems, curSize))

	// 分盘明细
	for drive, item := range detailItems {
		dItems, dSize, err := QueryRecycleBinDrive(drive)
		if err != nil {
			item.SetTitle(trf("drive_na", strings.TrimSuffix(drive, "\\")))
			continue
		}
		item.SetTitle(trf("drive_line", strings.TrimSuffix(drive, "\\"), dItems, FormatBytes(dSize)))
	}

	// 告警 → 通知 + 自动清空调度
	if fire {
		log.Println("告警触发, items:", items, "size:", size, "autoClean:", cfg.AutoClean)
		if cfg.AutoClean {
			go autoCleanCountdown(cfg.Thresholds())
		} else {
			SendAlertToast(curItems, curSize, cfg.Thresholds(), false)
		}
	}

	// 回落正常 → 归还风暴期间的堆内存（M3 内存优化）
	if level == LevelNormal && prevLevel != LevelNormal {
		debug.FreeOSMemory()
	}
	prevLevel = level
}

// autoCleanCountdown 自动清空：10s 复查仍超限才执行（手动清空/还原文件 = 自然撤销）
func autoCleanCountdown(t Thresholds) {
	SendAlertToast(curItems, curSize, t, true)
	time.Sleep(10 * time.Second)
	items, size, err := QueryRecycleBin()
	if err != nil {
		log.Println("自动清空复查失败，本轮跳过:", err)
		return
	}
	if ratio(items, size, t) < 1.0 {
		return // 复查不达标（用户已手动处理），自然撤销
	}
	if err := EmptyRecycleBin(); err != nil {
		log.Println("自动清空失败:", err)
		return
	}
	go SendInfoToast(tr("toast_cleaned_title"), trf("toast_cleaned_body", curItems, curSize))
	refreshAndReport(applyUpdate)
}

func onExit() {
	log.Println("onExit: systray 优雅退出") // 若日志出现此行 = 有消息触发了 Quit
}

// openRepo 用 rundll32 打开 GitHub 仓库页（无 cmd 窗口，不阻塞菜单线程）
func openRepo() {
	const repoURL = "https://github.com/woniu-code/BinWatcher"
	if err := exec.Command("rundll32", "url.dll,FileProtocolHandler", repoURL).Start(); err != nil {
		log.Println("打开仓库页失败:", err)
	}
}
