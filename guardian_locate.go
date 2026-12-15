//go:build windows

// guardian_locate.go — M6 定位桌面回收站图标
// 路线：Progman → SHELLDLL_DefView → SysListView32（桌面图标经典 ListView），
// 跨进程读条目文本（VirtualAllocEx + LVM_GETITEMTEXTW），按本地化名称匹配后
// 用 LVM_GETITEMPOSITION 取图标坐标。不匹配/失败 → 回退主屏工作区角落。
// 相比 COM IFolderView 路线：零依赖、无 vtable 手工计索引的脆弱性。
package main

import (
	"log"
	"strings"
	"syscall"
	"unicode/utf16"
	"unsafe"
)

var (
	procFindWindowW      = user32G.NewProc("FindWindowW")
	procFindWindowExW    = user32G.NewProc("FindWindowExW")
	procSendMessageTO    = user32G.NewProc("SendMessageTimeoutW")
	procGetWindowRectL   = user32G.NewProc("GetWindowRect")
	procGetWindowThreadPID = user32G.NewProc("GetWindowThreadProcessId")

	kernel32Locate = syscall.NewLazyDLL("kernel32.dll")
	procOpenProcess     = kernel32Locate.NewProc("OpenProcess")
	procVirtualAllocEx  = kernel32Locate.NewProc("VirtualAllocEx")
	procVirtualFreeEx   = kernel32Locate.NewProc("VirtualFreeEx")
	procWriteProcessMem = kernel32Locate.NewProc("WriteProcessMemory")
	procReadProcessMem  = kernel32Locate.NewProc("ReadProcessMemory")
	procCloseHandleL    = kernel32Locate.NewProc("CloseHandle")
)

const (
	lvmGetItemCount    = 0x1004
	lvmGetItemTextW    = 0x1073 // LVM_FIRST + 115（0x107B 是别的消息，读文本恒为空——真机踩坑）
	lvmGetItemPosition = 0x1010
	lvmGetItemRect     = 0x1012 // LVIR_ICON 读图标实际像素矩形（比 GETITEMSPACING 对图标大小变化更敏感）
	lvmGetItemSpacing  = 0x1031 // 返回 DWORD：LOWORD=宽 HIWORD=高
	lvirIcon           = 1
	lvifText           = 0x0001

	smtoAbortIfHung = 0x0002

	processVmRead     = 0x0010
	processVmWrite    = 0x0020
	processVmOperation = 0x0008
	memCommitReserve  = 0x3000
	pageReadWrite     = 0x04
)

// lvItemW x64 布局（lParam 在 40，对齐后总长 88）
type lvItemW struct {
	Mask       uint32  // 0
	IItem      int32   // 4
	ISubItem   int32   // 8
	State      uint32  // 12
	StateMask  uint32  // 16
	_          [4]byte // 20
	PszText    uintptr // 24
	CchTextMax int32   // 32
	IImage     int32   // 36
	LParam     uintptr // 40
	IIndent    int32   // 48
	IGroupId   int32   // 52
	CColumns   uint32  // 56
	_          [4]byte // 60
	PuColumns  uintptr // 64
	PiColFmt   uintptr // 72
	IGroup     int32   // 80
	_          [4]byte // 84 → 共 88
}

// 桌面回收站图标的常见本地化名称（匹配任一即可；都不中则回退屏幕角落）
var recycleBinNames = []string{
	"回收站", "Recycle Bin", "Corbeille", "Papierkorb", "Papelera de reciclaje",
	"Cestino", "ごみ箱", "휴지통", "Корзина", "Lixeira", "Prullenbak", "Kosz",
	"Çöp Kutusu", "Thùng rác", "Trash",
}

// findRecycleBinIconPos 回收站图标格右下角锚点 + 图标格高度（屏幕物理像素坐标）。
// 锚点取图标格右下角内侧：天兵画布底边中心对准它 → 倚靠感。
func findRecycleBinIconPos() (int, int, int, bool) {
	list := findDesktopListView()
	if list == 0 {
		log.Println("guardian 定位: 未找到桌面 SysListView32（桌面图标列表）")
		return 0, 0, 0, false
	}
	hProc := openListViewProcess(list)
	if hProc == 0 {
		log.Println("guardian 定位: 打开 explorer 进程失败")
		return 0, 0, 0, false
	}
	defer procCloseHandleL.Call(hProc)

	remote := remoteAlloc(hProc, 88+520+16)
	if remote == 0 {
		log.Println("guardian 定位: VirtualAllocEx 失败")
		return 0, 0, 0, false
	}
	defer procVirtualFreeEx.Call(hProc, remote, 0, 0x8000) // MEM_RELEASE

	// 图标单元格尺寸（角色高度自适应基准）
	spacing := sendListMsg(list, lvmGetItemSpacing, 0, 0)
	cellW := int(spacing & 0xFFFF)
	cellH := int(int32(spacing>>16) & 0xFFFF)
	if cellW <= 0 || cellH <= 0 {
		cellW, cellH = 76, 76
	}

	count := sendListMsg(list, lvmGetItemCount, 0, 0)
	var names []string
	for i := int32(0); i < int32(count); i++ {
		name, ok := listViewItemText(hProc, list, remote, i)
		if !ok {
			continue
		}
		names = append(names, name)
		if !isRecycleBinName(name) {
			continue
		}
		ix, iy, ok2 := listViewItemPos(hProc, list, remote, i)
		if !ok2 {
			log.Println("guardian 定位: 读图标坐标失败")
			return 0, 0, 0, false
		}
		// 客户区 → 屏幕原点（图标矩形/格子坐标都要加这个偏移）
		var lr gRect
		procGetWindowRectL.Call(list, uintptr(unsafe.Pointer(&lr)))
		// 图标实际像素矩形（LVIR_ICON）：角色高度随图标大小精确自适应
		ir := gRect{Left: lvirIcon}
		if ret, _, _ := procWriteProcessMem.Call(hProc, remote+88+520,
			uintptr(unsafe.Pointer(&ir)), 16, 0); ret == 0 {
			log.Println("guardian 定位: 写 RECT 失败")
			return 0, 0, 0, false
		}
		if sendListMsg(list, lvmGetItemRect, uintptr(uint32(i)), remote+88+520) == 0 {
			// 图标矩形读不到：退回格子推算（尺寸精度降级，位置仍准）
			log.Println("guardian 定位: LVM_GETITEMRECT 失败, 走格高")
			ax := int(lr.Left) + ix + cellW*3/4
			ay := int(lr.Top) + iy + cellH - 6
			return ax, ay, cellH, true
		}
		rbuf := make([]byte, 16)
		if ret, _, _ := procReadProcessMem.Call(hProc, remote+88+520,
			uintptr(unsafe.Pointer(&rbuf[0])), 16, 0); ret == 0 {
			log.Println("guardian 定位: 读图标矩形失败")
			return 0, 0, 0, false
		}
		rd := func(off int) int32 {
			return int32(uint32(rbuf[off]) | uint32(rbuf[off+1])<<8 | uint32(rbuf[off+2])<<16 | uint32(rbuf[off+3])<<24)
		}
		iconW := int(rd(8) - rd(0))  // right-left
		iconH := int(rd(12) - rd(4)) // bottom-top
		// 合法性校验：跨进程读到的矩形必须 sane，否则回退 spacing 锚点（防止天兵画到屏幕外）
		if iconW < 12 || iconW > 256 || iconH < 12 || iconH > 256 {
			log.Printf("guardian 定位: 图标矩形异常 raw=(%d,%d,%d,%d), 走格高",
				rd(0), rd(4), rd(8), rd(12))
			ax := int(lr.Left) + ix + cellW*3/4
			ay := int(lr.Top) + iy + cellH - 6
			return ax, ay, cellH, true
		}
		// 屏幕坐标锚点 = 图标矩形右下角内侧（倚靠感）
		ax := int(lr.Left) + int(rd(8)) - 6
		ay := int(lr.Top) + int(rd(12)) - 6
		log.Printf("guardian 定位: 命中 %q icon=(%d,%d) anchor=(%d,%d)", name, iconW, iconH, ax, ay)
		return ax, ay, iconH, true
	}
	log.Printf("guardian 定位: 桌面 %d 个图标未匹配回收站, 名称=%v", count, names)
	return 0, 0, 0, false
}

// isRecycleBinName 名称匹配（大小写不敏感，忽略空白）
func isRecycleBinName(name string) bool {
	n := strings.ToLower(strings.TrimSpace(name))
	if n == "" {
		return false
	}
	for _, cand := range recycleBinNames {
		if n == strings.ToLower(cand) {
			return true
		}
	}
	return false
}

// findDesktopListView Progman/WorkerW → SHELLDLL_DefView → SysListView32
func findDesktopListView() uintptr {
	findEx := procFindWindowExW
	progman, _, _ := procFindWindowW.Call(
		uintptr(unsafe.Pointer(mustUTF16("Progman"))), 0)
	if progman != 0 {
		if dv, _, _ := findEx.Call(progman, 0,
			uintptr(unsafe.Pointer(mustUTF16("SHELLDLL_DefView"))), 0); dv != 0 {
			lv, _, _ := findEx.Call(dv, 0,
				uintptr(unsafe.Pointer(mustUTF16("SysListView32"))), 0)
			if lv != 0 {
				return lv
			}
		}
	}
	// 壁纸轮换类工具会把 SHELLDLL_DefView 挂到 WorkerW 下，逐个找
	worker, _, _ := findEx.Call(0, 0,
		uintptr(unsafe.Pointer(mustUTF16("WorkerW"))), 0)
	for worker != 0 {
		if dv, _, _ := findEx.Call(worker, 0,
			uintptr(unsafe.Pointer(mustUTF16("SHELLDLL_DefView"))), 0); dv != 0 {
			lv, _, _ := findEx.Call(dv, 0,
				uintptr(unsafe.Pointer(mustUTF16("SysListView32"))), 0)
			if lv != 0 {
				return lv
			}
		}
		worker, _, _ = findEx.Call(0, worker,
			uintptr(unsafe.Pointer(mustUTF16("WorkerW"))), 0)
	}
	return 0
}

// openListViewProcess 打开 explorer 进程（VM 读写权限）
func openListViewProcess(list uintptr) uintptr {
	var pid uint32
	procGetWindowThreadPID.Call(list, uintptr(unsafe.Pointer(&pid)))
	if pid == 0 {
		return 0
	}
	h, _, _ := procOpenProcess.Call(processVmOperation|processVmRead|processVmWrite, 0, uintptr(pid))
	return h
}

// remoteAlloc 远程申请一块读写内存（LVITEMW + 文本缓冲 + POINT 复用区）
func remoteAlloc(hProc uintptr, size int) uintptr {
	p, _, _ := procVirtualAllocEx.Call(hProc, 0, uintptr(size), memCommitReserve, pageReadWrite)
	return p
}

// sendListMsg 带超时跨进程发消息（explorer 卡死时不拖垮自己）
func sendListMsg(hwnd, msg, wp, lp uintptr) uintptr {
	var result uintptr
	ret, _, _ := procSendMessageTO.Call(hwnd, msg, wp, lp, smtoAbortIfHung, 1000, uintptr(unsafe.Pointer(&result)))
	if ret == 0 {
		return 0
	}
	return result
}

// listViewItemText 读第 i 项显示名
func listViewItemText(hProc, list, remote uintptr, index int32) (string, bool) {
	item := lvItemW{
		Mask:       lvifText,
		IItem:      index,
		PszText:    remote + 88, // LVITEMW 实际长度 88，文本缓冲紧随其后
		CchTextMax: 260,
	}
	if ret, _, _ := procWriteProcessMem.Call(hProc, remote,
		uintptr(unsafe.Pointer(&item)), unsafe.Sizeof(item), 0); ret == 0 {
		return "", false
	}
	if sendListMsg(list, lvmGetItemTextW, uintptr(uint32(index)), remote) == 0 {
		return "", false
	}
	buf := make([]byte, 520)
	if ret, _, _ := procReadProcessMem.Call(hProc, remote+88,
		uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), 0); ret == 0 {
		return "", false
	}
	u16 := (*[260]uint16)(unsafe.Pointer(&buf[0]))[:]
	end := 0
	for end < 260 && u16[end] != 0 {
		end++
	}
	return string(utf16.Decode(u16[:end])), true
}

// listViewItemPos 读第 i 项图标左上角（ListView 客户区坐标）
func listViewItemPos(hProc, list, remote uintptr, index int32) (int, int, bool) {
	if sendListMsg(list, lvmGetItemPosition, uintptr(uint32(index)), remote+88+520) == 0 {
		return 0, 0, false
	}
	buf := make([]byte, 8)
	if ret, _, _ := procReadProcessMem.Call(hProc, remote+88+520,
		uintptr(unsafe.Pointer(&buf[0])), 8, 0); ret == 0 {
		return 0, 0, false
	}
	x := int(int32(uint32(buf[0]) | uint32(buf[1])<<8 | uint32(buf[2])<<16 | uint32(buf[3])<<24))
	y := int(int32(uint32(buf[4]) | uint32(buf[5])<<8 | uint32(buf[6])<<16 | uint32(buf[7])<<24))
	return x, y, true
}
