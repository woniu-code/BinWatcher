//go:build windows

// guardian_play.go — M6 告警演出：敲门声 + 前台窗口微震 + 探身锚点计算
package main

import (
	"log"
	"syscall"
	"unsafe"
	"time"
)

var (
	winmm            = syscall.NewLazyDLL("winmm.dll")
	procPlaySoundW   = winmm.NewProc("PlaySoundW")

	procGetForegroundWindow = user32G.NewProc("GetForegroundWindow")
	procGetWindowRectG      = user32G.NewProc("GetWindowRect")
	procSetWindowPosG       = user32G.NewProc("SetWindowPos")
	procMonitorFromWindowG  = user32G.NewProc("MonitorFromWindow")
	procGetMonitorInfoWG    = user32G.NewProc("GetMonitorInfoW")
	procFindWindowWG        = user32G.NewProc("FindWindowW")
)

const (
	sndAsync    = 0x0001
	sndNodefault = 0x0002
	sndMemory   = 0x0004

	swpNoSize     = 0x0001
	swpNoZOrder   = 0x0004
	swpNoActivate = 0x0010

	monDefaultToNearest = 0x00000002
)

type gRect struct{ Left, Top, Right, Bottom int32 }
type gMonitorInfo struct {
	CbSize    uint32
	RcMonitor gRect
	RcWork    gRect
	DwFlags   uint32
}

// guardianAlertPerformance fire 瞬间的全套演出（独立 goroutine，全程 recover）
func guardianAlertPerformance() {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("guardian perform panic: %v", r)
		}
	}()
	playKnock()
	anchorX, anchorY, shook := shakeForegroundAndAnchor()
	if !shook {
		log.Println("前台为桌面/全屏：跳过震动，仅探身提醒")
	}
	guardianShowScene(sceneAlert, int32(anchorX), int32(anchorY))
}

// playKnock 播内嵌敲门声（异步，失败仅记日志）
func playKnock() {
	if len(guardianWavBytes) == 0 {
		return
	}
	ret, _, callErr := procPlaySoundW.Call(
		uintptr(unsafe.Pointer(&guardianWavBytes[0])),
		0,
		sndMemory|sndAsync|sndNodefault)
	if ret == 0 {
		log.Println("敲门声播放失败:", callErr)
	}
}

// shakeForegroundAndAnchor 前台窗口左右微震后精确还原；
// 返回蜗牛探身锚点（前台窗口右下角内侧）与是否实际执行了震动。
// 前台为桌面/全屏应用 → 不震动，锚点回退到回收站图标旁。
func shakeForegroundAndAnchor() (int, int, bool) {
	hwnd, _, _ := procGetForegroundWindow.Call()
	if hwnd == 0 {
		return guardianDesktopAnchor()
	}
	// 前台是桌面本身（Progman / 桌面视图）→ 桌面模式
	if isDesktopWindow(hwnd) {
		return guardianDesktopAnchor()
	}

	var r gRect
	var mi gMonitorInfo
	mi.CbSize = uint32(unsafe.Sizeof(mi))
	mon, _, _ := procMonitorFromWindowG.Call(hwnd, monDefaultToNearest)
	fullscreen := false
	if mon != 0 {
		if ret, _, _ := procGetMonitorInfoWG.Call(mon, uintptr(unsafe.Pointer(&mi))); ret != 0 {
			if ret2, _, _ := procGetWindowRectG.Call(hwnd, uintptr(unsafe.Pointer(&r))); ret2 != 0 {
				// 全屏（覆盖整个显示器）：游戏/视频/演示不受扰
				if r.Left <= mi.RcMonitor.Left && r.Right >= mi.RcMonitor.Right &&
					r.Top <= mi.RcMonitor.Top && r.Bottom >= mi.RcMonitor.Bottom {
					fullscreen = true
				}
			}
		}
	} else {
		procGetWindowRectG.Call(hwnd, uintptr(unsafe.Pointer(&r)))
	}

	if !fullscreen {
		const shake = 6
		type move struct{ dx int32; ms int }
		for _, mv := range []move{{shake, 50}, {-shake, 50}, {shake / 2, 45}, {-shake / 2, 45}, {0, 40}} {
			procSetWindowPosG.Call(hwnd, 0,
				uintptr(int64(r.Left)+int64(mv.dx)), uintptr(r.Top),
				0, 0, swpNoSize|swpNoZOrder|swpNoActivate)
			time.Sleep(time.Duration(mv.ms) * time.Millisecond)
		}
		procSetWindowPosG.Call(hwnd, 0,
			uintptr(r.Left), uintptr(r.Top),
			0, 0, swpNoSize|swpNoZOrder|swpNoActivate) // 精确还原
	}

	// 锚点：前台窗口右下角内侧（画布底边中心），clamp 到工作区
	ax := int(r.Right) - gCanvas/2 - 8
	ay := int(r.Bottom) - 6
	if mi.RcWork.Right != 0 || mi.RcWork.Bottom != 0 {
		if ax+gCanvas/2 > int(mi.RcWork.Right) {
			ax = int(mi.RcWork.Right) - gCanvas/2 - 8
		}
		if ay > int(mi.RcWork.Bottom) {
			ay = int(mi.RcWork.Bottom)
		}
		if ay-gCanvas < int(mi.RcWork.Top) {
			ay = int(mi.RcWork.Top) + gCanvas
		}
	}
	return ax, ay, !fullscreen
}

// isDesktopWindow 前台是否桌面本身
func isDesktopWindow(hwnd uintptr) bool {
	progman, _, _ := procFindWindowWG.Call(
		uintptr(unsafe.Pointer(mustUTF16("Progman"))), 0)
	if hwnd != 0 && hwnd == progman {
		return true
	}
	// WorkerW（壁纸轮换工具重组后的桌面层）上也可能是桌面视图
	defView, _, _ := user32G.NewProc("FindWindowExW").Call(
		progman, 0,
		uintptr(unsafe.Pointer(mustUTF16("SHELLDLL_DefView"))), 0)
	if defView != 0 {
		// 前台是该视图本身或其子级 → 视为桌面（简化判定：前台 == defView）
		return hwnd == defView
	}
	return false
}

// guardianDesktopAnchor 桌面模式锚点：回收站图标旁（重查），失败回退工作区角落
func guardianDesktopAnchor() (int, int, bool) {
	x, y, _, ok := findRecycleBinIconPos()
	if !ok {
		x, y = primaryWorkAreaBottomRight()
	}
	return x + 8, y, true
}

// primaryWorkAreaBottomRight 主屏工作区右下角（SPI_GETWORKAREA）
func primaryWorkAreaBottomRight() (int, int) {
	var r gRect
	procSystemParametersInfoW.Call(0x0030, 0, uintptr(unsafe.Pointer(&r)), 0)
	return int(r.Right) - gCanvas/2 - 16, int(r.Bottom) - 8
}

var procSystemParametersInfoW = user32G.NewProc("SystemParametersInfoW")

func mustUTF16(s string) *uint16 {
	p, _ := syscall.UTF16PtrFromString(s)
	return p
}
