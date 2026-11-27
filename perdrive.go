//go:build windows

// perdrive.go — 单盘回收站查询（复用 shell32.dll SHQueryRecycleBinW）
package main

import (
	"fmt"
	"syscall"
	"unsafe"
)

// QueryRecycleBinDrive 查询单个盘的回收站。root 形如 "C:\"
func QueryRecycleBinDrive(root string) (items int64, size int64, err error) {
	info := shQueryRBInfo{CbSize: uint32(unsafe.Sizeof(shQueryRBInfo{}))}
	ret, _, _ := procSHQueryRecycleBinW.Call(
		uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr(root))),
		uintptr(unsafe.Pointer(&info)),
	)
	if ret != 0 {
		return 0, 0, fmt.Errorf("SHQueryRecycleBinW(%s) failed: hr=0x%08x", root, int32(ret))
	}
	return info.NumItems, info.Size, nil
}
