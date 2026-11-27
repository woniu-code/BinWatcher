//go:build windows

// autostart.go — 开机自启：HKCU\...\Run 注册表值（当前用户级，无需管理员）
package main

import (
	"os"
	"strings"

	"golang.org/x/sys/windows/registry"
)

const (
	runKeyPath         = `Software\Microsoft\Windows\CurrentVersion\Run`
	autostartValueName = "BinWatcher"
)

// SetAutoStart 开/关开机自启
func SetAutoStart(enable bool) error {
	key, err := registry.OpenKey(registry.CURRENT_USER, runKeyPath, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer key.Close()
	if !enable {
		err := key.DeleteValue(autostartValueName)
		if err == registry.ErrNotExist {
			return nil // 本来就没开
		}
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	return key.SetStringValue(autostartValueName, `"`+exe+`"`)
}

// IsAutoStartOn 当前是否已启用（值存在且指向本 exe）
func IsAutoStartOn() bool {
	key, err := registry.OpenKey(registry.CURRENT_USER, runKeyPath, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer key.Close()
	exe, err := os.Executable()
	if err != nil {
		return false
	}
	v, _, err := key.GetStringValue(autostartValueName)
	if err != nil {
		return false
	}
	return strings.Contains(v, exe)
}
