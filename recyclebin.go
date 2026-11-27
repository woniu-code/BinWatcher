//go:build windows

// recyclebin.go — shell32.dll 回收站 API 封装
// 参考: https://learn.microsoft.com/windows/win32/api/shellapi/
package main

import (
	"fmt"
	"syscall"
	"unsafe"
)

var (
	shell32                  = syscall.NewLazyDLL("shell32.dll")
	procSHQueryRecycleBinW   = shell32.NewProc("SHQueryRecycleBinW")
	procSHEmptyRecycleBinW   = shell32.NewProc("SHEmptyRecycleBinW")
	procMessageBoxW          = user32.NewProc("MessageBoxW")
	user32                   = syscall.NewLazyDLL("user32.dll")
)

// SHQUERYRBINFO x64 布局：cbSize(4) + 4 字节对齐填充 + i64Size(8) + i64NumItems(8)，
// 与 MSVC x64 自然对齐一致，无需手动 padding。
type shQueryRBInfo struct {
	CbSize   uint32
	Size     int64 // 字节
	NumItems int64 // 个数
}

// QueryRecycleBin 查询全部盘符回收站（pszRootPath = NULL）。
// 返回总文件数与总字节数；查询失败时错误原样上抛，由调用方决定日志策略。
func QueryRecycleBin() (items int64, size int64, err error) {
	info := shQueryRBInfo{CbSize: uint32(unsafe.Sizeof(shQueryRBInfo{}))}
	// NULL 根路径 = 查询所有驱动器
	ret, _, callErr := procSHQueryRecycleBinW.Call(
		0, // LPCWSTR pszRootPath = NULL
		uintptr(unsafe.Pointer(&info)),
	)
	if ret != 0 { // HRESULT S_OK = 0
		return 0, 0, fmt.Errorf("SHQueryRecycleBinW failed: hr=0x%08x win32=%v", int32(ret), callErr)
	}
	return info.NumItems, info.Size, nil
}

// EmptyRecycleBin 静默清空全部回收站：无确认框、无进度 UI、无声音。
func EmptyRecycleBin() error {
	const flags = 0x1 | 0x2 | 0x4 // SHERB_NOCONFIRMATION | SHERB_NOPROGRESSUI | SHERB_NOSOUND
	ret, _, callErr := procSHEmptyRecycleBinW.Call(
		0,   // hwnd = 0 无窗口
		0,   // pszRootPath = NULL 全部盘符
		flags,
	)
	if ret != 0 {
		return fmt.Errorf("SHEmptyRecycleBinW failed: hr=0x%08x win32=%v", int32(ret), callErr)
	}
	return nil
}

// ConfirmAndEmpty 弹系统确认框后清空。返回用户是否确认。
func ConfirmAndEmpty(items int64, size string) (confirmed bool, err error) {
	const (
		mbOKCancel     = 0x01
		mbIconWarning  = 0x30
		mbSetForeground = 0x10000
		idOK           = 1
	)
	text := fmt.Sprintf("确认清空回收站？\n\n当前共 %d 个文件 / %s\n\n清空后无法从本工具恢复。", items, size)
	ret, _, _ := procMessageBoxW.Call(
		0,
		uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr(text))),
		uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr("BinWatcher — 清空回收站"))),
		mbOKCancel|mbIconWarning|mbSetForeground,
	)
	if ret != idOK {
		return false, nil
	}
	return true, EmptyRecycleBin()
}

// FormatBytes 人类可读大小。
func FormatBytes(b int64) string {
	const unit = 1024
	if b < unit {
		return fmt.Sprintf("%d B", b)
	}
	div, exp := int64(unit), 0
	for n := b / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.2f %cB", float64(b)/float64(div), "KMGTPE"[exp])
}
