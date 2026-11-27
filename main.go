//go:build windows

// main.go — BinWatcher：回收站看门人（M2）
// 托盘常驻 + $Recycle.Bin 事件监听 + 数量/大小双阈值三态提醒 + 二次确认一键清空
package main

import (
	"fmt"
	"log"

	"github.com/energye/systray"
)

var (
	statusItem *systray.MenuItem // 首行：回收站：N 个文件 / X MB（禁用态）
	emptyItem  *systray.MenuItem // 立即清空回收站...
)

func main() {
	systray.Run(onReady, onExit)
}

func onReady() {
	systray.SetIcon(iconNormal)
	systray.SetTooltip("BinWatcher — 回收站看门人")
	statusItem = systray.AddMenuItem("回收站：查询中...", "回收站当前状态（事件驱动自动刷新）")
	statusItem.Disable()
	systray.AddSeparator()
	emptyItem = systray.AddMenuItem("立即清空回收站...", "确认后静默清空回收站")
	systray.AddSeparator()
	quitItem := systray.AddMenuItem("退出", "退出 BinWatcher")

	// 清空动作（energye/systray 用回调而非 ClickedCh）
	emptyItem.Click(func() {
		items, size := curItems, curSize
		if items == 0 {
			return // 空回收站无需动作
		}
		confirmed, err := ConfirmAndEmpty(items, size)
		if err != nil {
			log.Println("清空失败:", err)
		}
		if confirmed || err == nil {
			refreshAndReport(applyUpdate) // 清空后立即刷新状态机（归零回落）
		}
	})

	quitItem.Click(systray.Quit)

	RunMonitor(applyUpdate)
}

// applyUpdate 把监控结果应用到 UI（图标三态 / 状态行 / tooltip / 告警通知）
func applyUpdate(items int64, size int64, level Level, fire bool) {
	curItems, curSize = items, FormatBytes(size)
	statusItem.SetTitle(fmt.Sprintf("回收站：%d 个文件 / %s", curItems, curSize))
	systray.SetIcon(iconFor(level))
	systray.SetTooltip(fmt.Sprintf("BinWatcher — 回收站：%d 个文件 / %s", curItems, curSize))
	if fire {
		SendAlertToast(curItems, curSize, DefaultThresholds)
	}
}

// 当前快照，供清空确认框文案使用
var (
	curItems int64
	curSize  string
)

func onExit() {}
