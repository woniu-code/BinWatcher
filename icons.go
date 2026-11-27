package main

// icons.go — 三态托盘图标（由 assets/gen_icon.py 生成）

import _ "embed"

//go:embed assets/icon_normal.ico
var iconNormal []byte

//go:embed assets/icon_caution.ico
var iconCaution []byte

//go:embed assets/icon_alert.ico
var iconAlert []byte

// iconFor 返回指定状态对应的图标
func iconFor(level Level) []byte {
	switch level {
	case LevelCaution:
		return iconCaution
	case LevelAlert:
		return iconAlert
	default:
		return iconNormal
	}
}
