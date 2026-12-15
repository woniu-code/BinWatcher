//go:build windows

// guardian.go — 桌面看门人小蜗牛（M6）
// 分层窗口（UpdateLayeredWindow）+ 帧动画 + 场景调度。
// 独立 goroutine + 独立消息泵（LockOSThread），所有窗口操作都在泵线程。
// 帧图 go:embed 自 assets/guardian（gen_guardian.py 生成），气泡文字已烘焙进 PNG（zh/en 各一套）。
// 透明像素对鼠标点击自动穿透（分层窗口命中测试特性），只有角色/气泡本体可点。
package main

import (
	"bytes"
	"embed"
	"image"
	"image/png"
	"log"
	"math"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"unsafe"
)

//go:embed assets/guardian/*.png assets/guardian/knock.wav
var guardianFS embed.FS

const (
	gCanvas        = 160 // 画布边长（物理像素，进程已 DPI aware）
	gAlertHoldSecs = 12  // 告警演出停留时长
)

// ---------- Win32 声明（guardian 专用前缀，避免与他处重名） ----------
var (
	user32G = syscall.NewLazyDLL("user32.dll")
	gdi32G  = syscall.NewLazyDLL("gdi32.dll")

	procRegisterClassExW   = user32G.NewProc("RegisterClassExW")
	procCreateWindowExW    = user32G.NewProc("CreateWindowExW")
	procDefWindowProcW     = user32G.NewProc("DefWindowProcW")
	procGetMessageW        = user32G.NewProc("GetMessageW")
	procDispatchMessageW   = user32G.NewProc("DispatchMessageW")
	procPostQuitMessage    = user32G.NewProc("PostQuitMessage")
	procPostMessageWG      = user32G.NewProc("PostMessageW")
	procDestroyWindowG     = user32G.NewProc("DestroyWindow")
	procShowWindowG        = user32G.NewProc("ShowWindow")
	procSetTimerG          = user32G.NewProc("SetTimer")
	procKillTimerG         = user32G.NewProc("KillTimer")
	procUpdateLayeredWin   = user32G.NewProc("UpdateLayeredWindow")
	procSetProcessDPIAware = user32G.NewProc("SetProcessDPIAware")
	procLoadCursorWG       = user32G.NewProc("LoadCursorW")

	procCreateCompatibleDCG = gdi32G.NewProc("CreateCompatibleDC")
	procCreateDIBSectionG   = gdi32G.NewProc("CreateDIBSection")
	procDeleteDCG           = gdi32G.NewProc("DeleteDC")
	procSelectObjectG       = gdi32G.NewProc("SelectObject")
	procDeleteObjectG       = gdi32G.NewProc("DeleteObject")
)

const (
	gWMAPPScene = 0x8000 + 1 // wParam = 场景 id
	gWMAPPQuit  = 0x8000 + 2
	gWMAPPRepos = 0x8000 + 3 // 重新定位（显示环境变化）

	swpNoMove = 0x0002

	wsPopUp           = 0x80000000
	wsExLayered       = 0x00080000
	wsExTopMost       = 0x00000008
	wsExToolWindow    = 0x00000080
	wsExNoActivate    = 0x08000000
	swShowNoActivate  = 4
	ulwAlpha          = 2
	acSrcOver         = 0
	acSrcAlpha        = 1
	wmLButtonDown     = 0x0201
	wmTimer           = 0x0113
	wmDisplayChange   = 0x007E
	wmDestroy         = 0x0002
)

type gPoint struct{ X, Y int32 }
type gSize struct{ CX, CY int32 }
type gBlendFunc struct {
	BlendOp             byte
	BlendFlags          byte
	SourceConstantAlpha byte
	AlphaFormat         byte
}
type gMsg struct {
	HWnd    uintptr
	Message uint32
	_       [4]byte
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	_       [4]byte
	Pt      gPoint
	_       [4]byte
}
type gWndClassEx struct {
	CbSize        uint32
	Style         uint32
	LpfnWndProc   uintptr
	CbClsExtra    int32
	CbWndExtra    int32
	HInstance     uintptr
	HIcon         uintptr
	HCursor       uintptr
	HbrBackground uintptr
	LpszMenuName  uintptr
	LpszClassName uintptr
	HIconSm       uintptr
}
type gBitmapInfoHeader struct {
	Size         uint32
	Width        int32
	Height       int32 // 负数 = 自顶向下
	Planes       uint16
	BitCount     uint16
	Compression  uint32
	SizeImage    uint32
	XPPM         int32
	YPPM         int32
	ClrUsed      uint32
	ClrImportant uint32
}

// ---------- 场景 ----------
const (
	sceneSleep = iota
	sceneCaution
	sceneAlert
	sceneEmpty // 空箱点击反馈：睡觉姿态 + 空箱气泡
)

type gScene struct {
	frames   [][]byte // 预乘 BGRA 帧数据
	fps      int
	holdSecs int // >0：播放 holdSecs 后自动回 sleep；0：无限循环
}

// ---------- 运行时状态 ----------
var guardianCtl struct {
	sync.Mutex
	running bool
	want    bool // config/菜单期望状态
	hwnd    uintptr
	chars   map[string][]byte // 纯角色帧（基准 160 画布，角色高约 104）
	bubbles map[string][]byte // 气泡层（固定尺寸不缩放，保证文字清晰）
	scenes  map[int]*gScene   // 缩放合成后的最终帧
	anchorX int32
	anchorY int32
	cellH   int // 桌面图标单元格高度（角色自适应基准）
}

var guardianWavBytes []byte // knock.wav（全局持有防 GC，SND_ASYNC 播放期仍需有效）

// guardianPrompting 清空确认框打开期间为 true（防多次点击叠窗）
var guardianPrompting atomic.Bool

// GuardianSetEnabled 启停看门人（菜单勾选/config 调用）
func GuardianSetEnabled(on bool) {
	guardianCtl.Lock()
	already := guardianCtl.running
	guardianCtl.want = on
	guardianCtl.Unlock()
	if on {
		if !already {
			go guardianMain()
		}
		return
	}
	if already {
		if h := guardianHwnd(); h != 0 {
			procPostMessageWG.Call(h, gWMAPPQuit, 0, 0)
		}
	}
}

// guardianEnabled 快照：want 且 running
func guardianEnabled() bool {
	guardianCtl.Lock()
	defer guardianCtl.Unlock()
	return guardianCtl.want && guardianCtl.running
}

// guardianOnUpdate 状态机跃迁回调（applyUpdate 调用；PostMessage 线程安全）
func guardianOnUpdate(level Level, fire bool) {
	if !guardianEnabled() {
		return
	}
	switch {
	case fire:
		go guardianAlertPerformance()
	case level == LevelCaution && prevLevel == LevelNormal:
		guardianShowScene(sceneCaution, 0, 0)
	case level == LevelNormal && prevLevel != LevelNormal:
		guardianShowScene(sceneSleep, 0, 0)
	}
}

func guardianHwnd() uintptr {
	guardianCtl.Lock()
	defer guardianCtl.Unlock()
	return guardianCtl.hwnd
}

// guardianShowScene 跨线程投递场景切换（x/y 非零时同时更新锚点）
func guardianShowScene(scene int32, x, y int32) {
	h := guardianHwnd()
	if h == 0 {
		return
	}
	if x != 0 || y != 0 {
		guardianCtl.Lock()
		guardianCtl.anchorX, guardianCtl.anchorY = x, y
		guardianCtl.Unlock()
	}
	procPostMessageWG.Call(h, gWMAPPScene, uintptr(scene), 0)
}

// guardianMain 守护线程：锁 OS 线程 → 建窗 → 消息泵
func guardianMain() {
	runtime.LockOSThread()
	guardianCtl.Lock()
	guardianCtl.running = true
	guardianCtl.Unlock()
	defer func() {
		if r := recover(); r != nil {
			log.Printf("guardian panic: %v", r)
		}
		guardianCtl.Lock()
		guardianCtl.running = false
		guardianCtl.hwnd = 0
		guardianCtl.Unlock()
	}()
	if err := guardianInitFrames(); err != nil {
		log.Println("guardian 帧图加载失败:", err)
		return
	}
	hwnd, err := guardianCreateWindow()
	if err != nil {
		log.Println("guardian 建窗失败:", err)
		return
	}
	guardianCtl.Lock()
	guardianCtl.hwnd = hwnd
	guardianCtl.Unlock()

	repositionGuardian()
	guardianScaleAndBuildScenes(guardianCtl.cellH)
	guardianShowScene(sceneSleep, 0, 0)
	procSetTimerG.Call(hwnd, 2, 30000, 0) // 30s 兜底同步（图标大小/位置无通知，轮询补偿）

	var msg gMsg
	for {
		ret, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if ret == 0 || int32(ret) == -1 {
			break
		}
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&msg)))
	}
}

// ---------- 帧图加载 ----------
func guardianInitFrames() error {
	charNames := []string{"sleep0", "sleep1", "alert0", "alert1", "alert2", "peek0", "peek1"}
	chars := make(map[string][]byte, len(charNames))
	for _, n := range charNames {
		raw, err := guardianFS.ReadFile("assets/guardian/char_" + n + ".png")
		if err != nil {
			return err
		}
		img, err := png.Decode(bytes.NewReader(raw))
		if err != nil {
			return err
		}
		nrgba := image.NewNRGBA(img.Bounds())
		for y := 0; y < img.Bounds().Dy(); y++ {
			for x := 0; x < img.Bounds().Dx(); x++ {
				nrgba.Set(x, y, img.At(x, y))
			}
		}
		chars[n] = nrgbaToBGRA(nrgba)
	}
	bubbles := make(map[string][]byte, 4)
	lang := "zh"
	if uiLang == LangEn {
		lang = "en"
	}
	for _, n := range []string{"full_" + lang, "caution_" + lang, "empty_" + lang} {
		raw, err := guardianFS.ReadFile("assets/guardian/bubble_" + n + ".png")
		if err != nil {
			return err
		}
		img, err := png.Decode(bytes.NewReader(raw))
		if err != nil {
			return err
		}
		nrgba := image.NewNRGBA(img.Bounds())
		for y := 0; y < img.Bounds().Dy(); y++ {
			for x := 0; x < img.Bounds().Dx(); x++ {
				nrgba.Set(x, y, img.At(x, y))
			}
		}
		bubbles[n] = nrgbaToBGRA(nrgba)
	}
	wav, err := guardianFS.ReadFile("assets/guardian/knock.wav")
	if err != nil {
		return err
	}
	guardianWavBytes = wav

	guardianCtl.Lock()
	guardianCtl.chars = chars
	guardianCtl.bubbles = bubbles
	guardianCtl.Unlock()
	return nil
}

// guardianScaleAndBuildScenes 合成场景帧；气泡固定原尺寸保证文字清晰。
// 尺寸来源：config guardian_size > 0 时用手动值；否则按回收站图标本体高度自适应。
// ⚠️ Win11 桌面列表控件对 GETITEMRECT/GETITEMSPACING 的尺寸部分返回假值（真机实测），
// auto 模式下实际锁定在格子推算值；要精确大小请用 guardian_size 手动指定。
func guardianScaleAndBuildScenes(iconH int) {
	targetH := 0
	source := ""
	if cfg.GuardianSize > 0 {
		targetH = cfg.GuardianSize
		source = "手动"
	} else {
		// 默认偏小不碍事：图标参考高（spacing 推算）的 0.8 倍 ≈ 61px
		targetH = iconH * 8 / 10
		source = "自动"
	}
	if targetH < 32 {
		targetH = 32
	}
	if targetH > 160 {
		targetH = 160
	}
	ratio := float64(targetH) / 104.0
	dw := int(float64(gCanvas)*ratio + 0.5)

	scaled := make(map[string][]byte, len(guardianCtl.chars))
	for n, f := range guardianCtl.chars {
		s := resizeBilinear(f, gCanvas, gCanvas, dw, dw)
		// 贴回 160 画布底部居中
		full := make([]byte, gCanvas*gCanvas*4)
		ox, oy := (gCanvas-dw)/2, gCanvas-dw
		for r := 0; r < dw; r++ {
			copy(full[(oy+r)*gCanvas*4+ox*4:], s[r*dw*4:(r+1)*dw*4])
		}
		scaled[n] = full
	}

	lang := "zh"
	if uiLang == LangEn {
		lang = "en"
	}
	guardianCtl.Lock()
	guardianCtl.cellH = iconH
	guardianCtl.scenes = map[int]*gScene{
		sceneSleep:   {frames: [][]byte{scaled["sleep0"], scaled["sleep1"]}, fps: 1},
		sceneCaution: {frames: [][]byte{
			overlayFrame(scaled["peek0"], guardianCtl.bubbles["caution_"+lang]),
			overlayFrame(scaled["peek1"], guardianCtl.bubbles["caution_"+lang]),
		}, fps: 2, holdSecs: 4},
		sceneAlert: {frames: [][]byte{
			scaled["alert0"],
			overlayFrame(scaled["alert1"], guardianCtl.bubbles["full_"+lang]),
			overlayFrame(scaled["alert2"], guardianCtl.bubbles["full_"+lang]),
		}, fps: 3, holdSecs: gAlertHoldSecs},
		sceneEmpty: {frames: [][]byte{
			overlayFrame(scaled["sleep0"], guardianCtl.bubbles["empty_"+lang]),
			overlayFrame(scaled["sleep1"], guardianCtl.bubbles["empty_"+lang]),
		}, fps: 1, holdSecs: 3},
	}
	guardianCtl.Unlock()
	log.Printf("guardian 角色高度: %dpx（%s, 图标参考高 %dpx）", targetH, source, iconH)
}

// overlayFrame 预乘 BGRA 的 src-over 合成
func overlayFrame(dst, src []byte) []byte {
	out := make([]byte, len(dst))
	copy(out, dst)
	for i := 0; i+3 < len(src); i += 4 {
		a := uint32(src[i+3])
		if a == 0 {
			continue
		}
		ia := 255 - a
		for c := 0; c < 4; c++ {
			out[i+c] = byte((uint32(src[i+c])*255/255 + uint32(out[i+c])*ia/255) >> 0)
		}
		out[i+3] = byte(minu32(255, uint32(src[i+3])+uint32(out[i+3])*ia/255))
	}
	return out
}

func minu32(a, b uint32) uint32 {
	if a < b {
		return a
	}
	return b
}

// resizeBilinear 双线性缩放预乘 BGRA（预乘空间插值数学上正确）
func resizeBilinear(src []byte, sw, sh, dw, dh int) []byte {
	dst := make([]byte, dw*dh*4)
	xmap := make([]struct {
		i0, i1 int
		wx     float64
	}, dw)
	for dx := 0; dx < dw; dx++ {
		fx := (float64(dx) + 0.5) * float64(sw) / float64(dw) - 0.5
		x0 := int(math.Floor(fx))
		if x0 < 0 {
			x0 = 0
		}
		if x0 > sw-1 {
			x0 = sw - 1
		}
		x1 := x0 + 1
		if x1 > sw-1 {
			x1 = sw - 1
		}
		if fx < 0 {
			fx = 0
		}
		wx := fx - math.Floor(fx)
		xmap[dx].i0, xmap[dx].i1, xmap[dx].wx = x0, x1, wx
	}
	for dy := 0; dy < dh; dy++ {
		fy := (float64(dy) + 0.5) * float64(sh) / float64(dh) - 0.5
		if fy < 0 {
			fy = 0
		}
		y0 := int(math.Floor(fy))
		if y0 > sh-1 {
			y0 = sh - 1
		}
		y1 := y0 + 1
		if y1 > sh-1 {
			y1 = sh - 1
		}
		wy := fy - math.Floor(fy)
		for dx := 0; dx < dw; dx++ {
			m := xmap[dx]
			for c := 0; c < 4; c++ {
				p00 := float64(src[(y0*sw+m.i0)*4+c])
				p01 := float64(src[(y0*sw+m.i1)*4+c])
				p10 := float64(src[(y1*sw+m.i0)*4+c])
				p11 := float64(src[(y1*sw+m.i1)*4+c])
				top := p00 + (p01-p00)*m.wx
				bot := p10 + (p11-p10)*m.wx
				dst[(dy*dw+dx)*4+c] = byte(top + (bot-top)*wy + 0.5)
			}
		}
	}
	return dst
}

// nrgbaToBGRA NRGBA → 预乘 alpha 的 BGRA（UpdateLayeredWindow 要求）
func nrgbaToBGRA(img *image.NRGBA) []byte {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	out := make([]byte, w*h*4)
	for y := 0; y < h; y++ {
		src := img.Pix[y*img.Stride : y*img.Stride+w*4]
		dst := out[y*w*4 : (y+1)*w*4]
		for x := 0; x < w; x++ {
			r, g, b, a := src[x*4], src[x*4+1], src[x*4+2], src[x*4+3]
			dst[x*4] = byte(uint16(b) * uint16(a) / 255)
			dst[x*4+1] = byte(uint16(g) * uint16(a) / 255)
			dst[x*4+2] = byte(uint16(r) * uint16(a) / 255)
			dst[x*4+3] = a
		}
	}
	return out
}

// ---------- 建窗与渲染 ----------
func guardianCreateWindow() (uintptr, error) {
	className, _ := syscall.UTF16PtrFromString("BinWatcherGuardian")
	arrowCursor, _, _ := procLoadCursorWG.Call(0, 32512) // IDC_ARROW：不设光标悬停会一直显示忙碌圈
	wc := gWndClassEx{
		CbSize:        uint32(unsafe.Sizeof(gWndClassEx{})),
		LpfnWndProc:   syscall.NewCallback(guardianWndProc),
		HCursor:       arrowCursor,
		LpszClassName: uintptr(unsafe.Pointer(className)),
	}
	ret, _, callErr := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
	if ret == 0 {
		return 0, callErr
	}
	title, _ := syscall.UTF16PtrFromString("BinWatcher Guardian")
	h, _, callErr := procCreateWindowExW.Call(
		wsExLayered|wsExTopMost|wsExToolWindow|wsExNoActivate,
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(title)),
		wsPopUp,
		0, 0, gCanvas, gCanvas,
		0, 0, 0, 0)
	if h == 0 {
		return 0, callErr
	}
	procShowWindowG.Call(h, swShowNoActivate)
	return h, nil
}

// drawFrame 把帧数据贴屏。
// ULW 硬性要求：hdcSrc 必须选入 32bpp DIB Section（CreateCompatibleBitmap 的 DDB 会让
// UpdateLayeredWindow 静默失败、窗口永远空白——M6 真机踩坑）。
// ppvBits 用 *unsafe.Pointer 直接收指针，避免 uintptr→unsafe.Pointer 转换（vet 干净）。
func drawFrame(hwnd uintptr, data []byte) {
	guardianCtl.Lock()
	ax, ay := guardianCtl.anchorX, guardianCtl.anchorY
	guardianCtl.Unlock()

	var bmi gBitmapInfoHeader
	bmi.Size = uint32(unsafe.Sizeof(bmi))
	bmi.Width = gCanvas
	bmi.Height = -gCanvas
	bmi.Planes = 1
	bmi.BitCount = 32
	var bits unsafe.Pointer
	hdcMem, _, _ := procCreateCompatibleDCG.Call(0)
	if hdcMem == 0 {
		log.Println("guardian: CreateCompatibleDC 失败")
		return
	}
	defer procDeleteDCG.Call(hdcMem)
	hbmp, _, callErr := procCreateDIBSectionG.Call(
		hdcMem, uintptr(unsafe.Pointer(&bmi)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if hbmp == 0 || bits == nil {
		log.Println("guardian: CreateDIBSection 失败:", callErr)
		return
	}
	defer procDeleteObjectG.Call(hbmp)
	procSelectObjectG.Call(hdcMem, hbmp)
	copy((*[gCanvas * gCanvas * 4]byte)(bits)[:], data)

	dst := gPoint{X: ax - gCanvas/2, Y: ay - gCanvas} // 画布底边中心 = 锚点
	sz := gSize{CX: gCanvas, CY: gCanvas}
	zero := gPoint{}
	blend := gBlendFunc{BlendOp: acSrcOver, SourceConstantAlpha: 255, AlphaFormat: acSrcAlpha}
	// 签名顺序：hWnd, hdcDst, pptDst, psize, hdcSrc, pptSrc, crKey, pblend, dwFlags
	ret, _, callErr := procUpdateLayeredWin.Call(
		hwnd, 0,
		uintptr(unsafe.Pointer(&dst)), uintptr(unsafe.Pointer(&sz)),
		hdcMem, uintptr(unsafe.Pointer(&zero)),
		0, uintptr(unsafe.Pointer(&blend)), ulwAlpha)
	if ret == 0 {
		log.Printf("guardian: UpdateLayeredWindow 失败 anchor=(%d,%d): %v", ax, ay, callErr)
	}
}

// repositionGuardian 锚点 = 回收站图标右缘中点；失败回退主屏工作区右下角
func repositionGuardian() {
	x, y, iconH, ok := findRecycleBinIconPos()
	source := "回收站图标右下"
	if !ok {
		x, y = primaryWorkAreaBottomRight()
		iconH = 48 // 回退基准：常规中图标桌面
		source = "回退：主屏工作区右下角"
	}
	log.Printf("guardian 锚点(%s): (%d,%d) iconH=%d", source, x, y, iconH)
	guardianCtl.Lock()
	changed := guardianCtl.anchorX != int32(x) || guardianCtl.anchorY != int32(y) ||
		guardianCtl.cellH != iconH
	guardianCtl.anchorX, guardianCtl.anchorY = int32(x), int32(y)
	guardianCtl.cellH = iconH
	guardianCtl.Unlock()
	if changed {
		guardianScaleAndBuildScenes(iconH)
	}
}

// ---------- 窗口过程（经 RegisterClass 回调进入，跑在泵线程） ----------
var gCurScene int
var gCurFrame int
var gTick int

func guardianWndProc(hwnd uintptr, msg uintptr, wp, lp uintptr) uintptr {
	switch msg {
	case gWMAPPScene:
		guardianCtl.Lock()
		sc := guardianCtl.scenes[int(wp)]
		guardianCtl.Unlock()
		if sc == nil {
			return 0
		}
		// 置顶策略：演出（告警/预警）临时置顶保证可见，睡觉/空箱气泡退回普通层级。
		// 两补码：HWND_TOPMOST=-1（^0），HWND_NOTOPMOST=-2（^1）——之前 ^1/^2 全错位导致
		// sleep 传了 HWND_MESSAGE(-3)、TOPMOST 传了 NOTOPMOST，SetWindowPos 静默失败
		zOrder := ^uintptr(1) // HWND_NOTOPMOST
		if int(wp) == sceneAlert || int(wp) == sceneCaution {
			zOrder = ^uintptr(0) // HWND_TOPMOST
		}
		procSetWindowPosG.Call(hwnd, zOrder, 0, 0, 0, 0, swpNoSize|swpNoMove|swpNoActivate)
		gCurScene, gCurFrame, gTick = int(wp), 0, 0
		drawFrame(hwnd, sc.frames[0])
		procSetTimerG.Call(hwnd, 1, uintptr(1000/maxi(sc.fps, 1)), 0)
		return 0
	case wmTimer:
		if wp == 2 {
			// 30s 兜底同步：桌面图标大小/位置变化没有系统通知，轮询补偿
			repositionGuardian()
			if d := guardianCurFrameData(); d != nil {
				drawFrame(hwnd, d)
			}
			return 0
		}
		guardianCtl.Lock()
		sc := guardianCtl.scenes[gCurScene]
		guardianCtl.Unlock()
		if sc == nil {
			return 0
		}
		gCurFrame++
		gTick++
		if gCurFrame >= len(sc.frames) {
			if sc.holdSecs > 0 {
				if gTick >= sc.holdSecs*sc.fps {
					// 演出结束：归位（重新定位回收站）→ 缩回睡觉态
					repositionGuardian()
					guardianShowScene(sceneSleep, 0, 0)
					return 0
				}
				gCurFrame = 0 // 未到 hold 时长：从头循环（举牌晃动）
			} else {
				gCurFrame = 0
			}
		}
		drawFrame(hwnd, sc.frames[gCurFrame])
		return 0
	case wmLButtonDown:
		// 点击角色：有文件 → 确认清空（防连点叠窗）；空箱 → 趣味气泡反馈
		if curItems == 0 {
			guardianShowScene(sceneEmpty, 0, 0)
			return 0
		}
		if !guardianPrompting.CompareAndSwap(false, true) {
			return 0
		}
		go func() {
			defer guardianPrompting.Store(false)
			defer func() {
				if r := recover(); r != nil {
					log.Printf("guardian click panic: %v", r)
				}
			}()
			promptClear()
			repositionGuardian() // 清理后归位
			guardianShowScene(sceneSleep, 0, 0)
		}()
		return 0
	case wmDisplayChange, gWMAPPRepos:
		repositionGuardian()
		guardianScaleAndBuildScenes(guardianCtl.cellH)
		guardianShowScene(sceneSleep, 0, 0)
		return 0
	case gWMAPPQuit:
		procKillTimerG.Call(hwnd, 1)
		procDestroyWindowG.Call(hwnd)
		return 0
	case wmDestroy:
		procPostQuitMessage.Call(0)
		return 0
	}
	ret, _, _ := procDefWindowProcW.Call(hwnd, msg, wp, lp)
	return ret
}

// guardianCurFrameData 当前场景当前帧（30s 兜底同步重绘用）
func guardianCurFrameData() []byte {
	guardianCtl.Lock()
	sc := guardianCtl.scenes[gCurScene]
	guardianCtl.Unlock()
	if sc == nil || len(sc.frames) == 0 {
		return nil
	}
	idx := gCurFrame
	if idx >= len(sc.frames) {
		idx = 0
	}
	return sc.frames[idx]
}

func maxi(a, b int) int {
	if a > b {
		return a
	}
	return b
}
