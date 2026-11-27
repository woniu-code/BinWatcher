//go:build windows

// main.go — BinWatcher：回收站看门人（M1）
// 托盘常驻 + 实时查询回收站数量/大小 + 二次确认一键清空
package main

import (
	_ "embed"
	"fmt"
	"log"
	"time"

	"github.com/energye/systray"
)

//go:embed assets/icon.ico
var iconBytes []byte

// 状态行与菜单项句柄，onReady 中创建，定时刷新中更新
var (
	statusItem   *systray.MenuItem // 首行：回收站：N 个文件 / X MB（禁用态）
	emptyItem    *systray.MenuItem // 立即清空回收站...
	// 当前快照，供清空确认框文案使用
	curItems int64
	curSize  string
)

func main() {
	systray.Run(onReady, onExit)
}

func onReady() {
	systray.SetIcon(iconBytes)
	systray.SetTooltip("BinWatcher — 回收站看门人")
	statusItem = systray.AddMenuItem("回收站：查询中...", "回收站当前状态（每 10 秒自动刷新）")
	statusItem.Disable()
	systray.AddSeparator()
	emptyItem = systray.AddMenuItem("立即清空回收站...", "确认后静默清空回收站")
	systray.AddSeparator()
	quitItem := systray.AddMenuItem("退出", "退出 BinWatcher")

	refresh()

	// 定时刷新（M2 换成事件监听 + 轮询兜底）
	go func() {
		ticker := time.NewTicker(10 * time.Second)
		defer ticker.Stop()
		for range ticker.C {
			refresh()
		}
	}()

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
			refresh()
		}
	})

	quitItem.Click(systray.Quit)
}

// refresh 查询回收站并更新托盘状态行与 tooltip。查询失败时状态行显示错误提示。
func refresh() {
	items, size, err := QueryRecycleBin()
	if err != nil {
		log.Println("查询失败:", err)
		statusItem.SetTitle("回收站：查询失败（10 秒后重试）")
		return
	}
	curItems, curSize = items, FormatBytes(size)
	statusItem.SetTitle(fmt.Sprintf("回收站：%d 个文件 / %s", curItems, curSize))
	systray.SetTooltip(fmt.Sprintf("BinWatcher — 回收站：%d 个文件 / %s", curItems, curSize))
}

func onExit() {}
