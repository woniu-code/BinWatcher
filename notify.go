package main

// notify.go — 系统通知封装（beeep）。异步尽力而为：失败只记日志，不影响主流程。

import (
	"fmt"
	"log"

	"github.com/gen2brain/beeep"
)

// SendAlertToast 弹告警 Toast（通知中心可见，自动消失）。
func SendAlertToast(items int64, size string, t Thresholds) {
	title := "BinWatcher · 回收站已超限"
	msg := fmt.Sprintf(
		"%d 个文件 / %s（阈值 %d 个 / %.0f GB）\n右键托盘图标可一键清空",
		items, size, t.MaxItems, float64(t.MaxBytes)/(1<<30),
	)
	go func() {
		// beeep 内部 panic 时（如通知服务不可用）不拖垮主程序
		defer func() {
			if r := recover(); r != nil {
				log.Println("通知异常:", r)
			}
		}()
		if err := beeep.Alert(title, msg, ""); err != nil {
			log.Println("通知发送失败:", err)
		}
	}()
}
