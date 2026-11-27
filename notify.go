package main

// notify.go — 系统通知封装（beeep）。异步尽力而为：失败只记日志，不影响主流程。

import (
	"fmt"
	"log"

	"github.com/gen2brain/beeep"
)

// toast 异步发送，内部 panic 不拖垮主程序
func toast(title, msg string) {
	go func() {
		defer func() {
			if r := recover(); r != nil {
				log.Println("通知异常:", r)
			}
		}()
		log.Println("发送通知:", title)
		if err := beeep.Alert(title, msg, ""); err != nil {
			log.Println("通知发送失败:", err)
		}
		log.Println("通知发送完成")
	}()
}

// SendAlertToast 告警通知（autoClean=true 时提示即将自动清空）
func SendAlertToast(items int64, size string, t Thresholds, autoClean bool) {
	title := "BinWatcher · 回收站已超限"
	var msg string
	if autoClean {
		msg = fmt.Sprintf(
			"%d 个文件 / %s（阈值 %d 个 / %.0f GB）\n10 秒后自动清空，如已手动处理将自动取消\n\n关闭此功能：托盘菜单「自动清空」",
			items, size, t.MaxItems, float64(t.MaxBytes)/(1<<30),
		)
	} else {
		msg = fmt.Sprintf(
			"%d 个文件 / %s（阈值 %d 个 / %.0f GB）\n点击托盘图标可一键清空",
			items, size, t.MaxItems, float64(t.MaxBytes)/(1<<30),
		)
	}
	toast(title, msg)
}

// SendInfoToast 普通信息通知
func SendInfoToast(title, msg string) {
	toast(title, msg)
}
