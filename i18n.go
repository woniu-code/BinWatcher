//go:build windows

// i18n.go — 中英双语 UI 字符串表（M5）
// 语言判定：cfg.lang = zh/en 强制；auto/缺字段/非法值 → 系统语言探测
//（GetUserDefaultUILanguage 主语言 zh → 中文，其余 → 英文）。
// 语言启动时确定，运行中不切换；key 缺失回退英文表，再回退 key 本身。
package main

import (
	"fmt"
	"log"
)

// Lang 界面语言
type Lang string

const (
	LangAuto Lang = "auto"
	LangZh   Lang = "zh"
	LangEn   Lang = "en"
)

var procGetUserDefaultUILanguage = kernel32.NewProc("GetUserDefaultUILanguage")

// uiLang 当前生效语言（initLang 在 main 里调用后只读）
var uiLang = LangZh

// detectSystemLang 系统显示语言探测：主语言 0x04 = 中文
func detectSystemLang() Lang {
	lid, _, _ := procGetUserDefaultUILanguage.Call()
	if lid&0xFF == 0x04 {
		return LangZh
	}
	return LangEn
}

// initLang 依据配置确定界面语言，在 systray.Run 之前调用
func initLang(cfg Config) {
	switch Lang(cfg.Lang) {
	case LangZh, LangEn:
		uiLang = Lang(cfg.Lang)
	default: // auto / 空值 / 非法值（非法值已在 LoadConfig 告警）
		uiLang = detectSystemLang()
	}
	log.Println("UI language:", uiLang)
}

// msgTable 全部 UI 文案（key 清单见 docs/M5 设计文档.md 第 4 节）
var msgTable = map[Lang]map[string]string{
	LangZh: {
		"status_querying":       "回收站：查询中...",
		"status_hint":           "回收站当前状态（事件驱动自动刷新）",
		"status_line":           "回收站：%d 个文件 / %s",
		"detail_parent":         "分盘明细 ▸",
		"detail_parent_hint":    "各盘回收站占用",
		"detail_querying":       "%s盘：查询中...",
		"detail_hint":           "该盘回收站占用",
		"drive_line":            "%s盘：%d 个 / %s",
		"drive_na":              "%s盘：--",
		"menu_empty":            "立即清空回收站...",
		"menu_empty_hint":       "确认后静默清空回收站",
		"menu_auto_clean":       "自动清空（超阈值后 10 秒）",
		"menu_auto_clean_hint":  "告警触发后 10 秒复查仍超限则自动清空；修改需重启程序",
		"menu_autostart":        "开机自启",
		"menu_autostart_hint":   "随 Windows 登录自动启动",
		"menu_open_config":      "打开配置文件（修改后重启生效）",
		"menu_open_config_hint": "notepad 打开 config.json",
		"menu_about":            "关于 BinWatcher v%s",
		"menu_about_hint":       "开源仓库：github.com/woniu-code/BinWatcher",
		"menu_quit":             "退出",
		"menu_quit_hint":        "退出 BinWatcher",
		"menu_guardian":         "桌面看守人",
		"menu_guardian_hint":    "天兵常驻桌面看守回收站，告警时敲门提醒",
		"app_tooltip":           "BinWatcher — 回收站看门人",
		"tooltip_status":        "BinWatcher — 回收站：%d 个文件 / %s",
		"dialog_empty_title":    "BinWatcher — 清空回收站",
		"dialog_empty_body":     "确认清空回收站？\n\n当前共 %d 个文件 / %s\n\n清空后无法从本工具恢复。",
		"toast_limit_title":     "BinWatcher · 回收站已超限",
		"toast_alert_body":      "%d 个文件 / %s（阈值 %d 个 / %.0f GB）\n点击托盘图标可一键清空",
		"toast_autoclean_body":  "%d 个文件 / %s（阈值 %d 个 / %.0f GB）\n10 秒后自动清空，如已手动处理将自动取消\n\n关闭此功能：托盘菜单「自动清空」",
		"toast_cleaned_title":   "BinWatcher 已自动清空回收站",
		"toast_cleaned_body":    "清理了 %d 个文件 / %s",
	},
	LangEn: {
		"status_querying":       "Recycle Bin: checking...",
		"status_hint":           "Live recycle bin status (event-driven refresh)",
		"status_line":           "Recycle Bin: %d files / %s",
		"detail_parent":         "Per-drive details ▸",
		"detail_parent_hint":    "Per-drive recycle bin usage",
		"detail_querying":       "%s: checking...",
		"detail_hint":           "Recycle bin usage on this drive",
		"drive_line":            "%s: %d items / %s",
		"drive_na":              "%s: --",
		"menu_empty":            "Empty Recycle Bin...",
		"menu_empty_hint":       "Confirm, then empty silently",
		"menu_auto_clean":       "Auto empty (10s after limit)",
		"menu_auto_clean_hint":  "Auto empties if still over limit after a 10s recheck; restart to change",
		"menu_autostart":        "Start with Windows",
		"menu_autostart_hint":   "Run automatically at sign-in",
		"menu_open_config":      "Open config file (restart to apply)",
		"menu_open_config_hint": "Open config.json in Notepad",
		"menu_about":            "About BinWatcher v%s",
		"menu_about_hint":       "Open-source repo: github.com/woniu-code/BinWatcher",
		"menu_quit":             "Quit",
		"menu_quit_hint":        "Exit BinWatcher",
		"menu_guardian":         "Desktop guardian",
		"menu_guardian_hint":    "A celestial guard watches the Recycle Bin on your desktop and knocks when it is full",
		"app_tooltip":           "BinWatcher — Recycle Bin Watchdog",
		"tooltip_status":        "BinWatcher — Recycle Bin: %d files / %s",
		"dialog_empty_title":    "BinWatcher — Empty Recycle Bin",
		"dialog_empty_body":     "Empty the Recycle Bin?\n\nCurrently %d files / %s.\n\nThey cannot be restored from this tool.",
		"toast_limit_title":     "BinWatcher · Recycle Bin limit reached",
		"toast_alert_body":      "%d files / %s (limit: %d items / %.0f GB)\nClick the tray icon to empty it",
		"toast_autoclean_body":  "%d files / %s (limit: %d items / %.0f GB)\nAuto-emptying in 10 seconds; cancels if you empty it first\n\nTo disable: tray menu \"Auto empty\"",
		"toast_cleaned_title":   "BinWatcher auto-emptied the Recycle Bin",
		"toast_cleaned_body":    "Removed %d files / %s",
	},
}

// tr 取词：当前语言 → 英文兜底 → key 本身（正常由完整性测试兜住）
func tr(key string) string {
	if s, ok := msgTable[uiLang][key]; ok {
		return s
	}
	if s, ok := msgTable[LangEn][key]; ok {
		return s
	}
	return key
}

// trf 取词并格式化
func trf(key string, args ...interface{}) string {
	return fmt.Sprintf(tr(key), args...)
}
