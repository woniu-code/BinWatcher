//go:build windows

package main

// monitor.go — 回收站变化监控
//
// 双通道：
//  1. 事件：ReadDirectoryChangesW 监听各固定盘 $Recycle.Bin 子树，
//     $I 元数据文件的创建/删除 = 文件进/出回收站（只看当前用户，场景已覆盖）
//  2. 兜底：30s 轮询（事件漏报、USB 插拔、监听协程异常自愈）
//
// 去抖：事件到达后合并 800ms 内的后续事件，只触发一次查询
//（AI IDE 批量删除一次产生上千个 $I 文件，不去抖会查询风暴）。

import (
	"fmt"
	"log"
	"path/filepath"
	"runtime/debug"
	"strings"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"
)

const (
	debounceDelay  = 800 * time.Millisecond
	fallbackPeriod = 30 * time.Second
	watchBufferLen = 64 * 1024
)

var (
	kernel32                  = syscall.NewLazyDLL("kernel32.dll")
	procGetLogicalDrives      = kernel32.NewProc("GetLogicalDrives")
	procGetDriveTypeW         = kernel32.NewProc("GetDriveTypeW")
	procCreateFileW           = kernel32.NewProc("CreateFileW")
	procReadDirectoryChangesW = kernel32.NewProc("ReadDirectoryChangesW")
)

// OnUpdate 监控回调：items/size 最新查询值，level 状态机结果，fire 需要弹告警
type OnUpdate func(items int64, size int64, level Level, fire bool)

// RunMonitor 启动事件监听 + 兜底轮询，并立即执行一次刷新。阻塞调用方无关，
// 内部全部 goroutine 化，本身立即返回。
func RunMonitor(onUpdate OnUpdate) {
	ping := make(chan struct{}, 1) // 信号量：1 表示有待处理的变更

	go startWatchers(ping)
	go func() {
		timer := time.NewTimer(0)
		if !timer.Stop() {
			<-timer.C
		}
		ticker := time.NewTicker(fallbackPeriod)
		defer ticker.Stop()
		for {
			select {
			case <-ping:
				// 去抖：重置 800ms 合并窗口
				if !timer.Stop() {
					select {
					case <-timer.C:
					default:
					}
				}
				timer.Reset(debounceDelay)
			case <-timer.C:
				refreshAndReport(onUpdate)
			case <-ticker.C:
				refreshAndReport(onUpdate)
			}
		}
	}()

	refreshAndReport(onUpdate) // 启动时立即刷一次
}

// refreshAndReport 查询回收站 → 状态机 → 回调
func refreshAndReport(onUpdate OnUpdate) {
	items, size, err := QueryRecycleBin()
	if err != nil {
		log.Println("查询失败:", err)
		return
	}
	level, fire := sm.Update(items, size, cfg.Thresholds())
	applyUpdateGuarded(onUpdate, items, size, level, fire)
}

// applyUpdateGuarded 带兜底 recover：回调 panic 只记日志不杀进程（goroutine panic 默认会终止整个进程）
func applyUpdateGuarded(onUpdate OnUpdate, items int64, size int64, level Level, fire bool) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("applyUpdate panic: %v\n%s", r, debug.Stack())
		}
	}()
	onUpdate(items, size, level, fire)
}

// sm 全局状态机（单 goroutine 消费，无需加锁：timer/ticker 两个分支都在同一循环协程）
var sm = NewStateMachine()

// startWatchers 为每个固定盘启动 $Recycle.Bin 监听协程，异常退出自动重建（指数退避）
func startWatchers(ping chan<- struct{}) {
	for _, drive := range fixedDrives() {
		go superviseWatch(drive, ping)
	}
}

// fixedDrives 枚举固定磁盘（DRIVE_FIXED=3），返回形如 "C:\" 的列表
func fixedDrives() []string {
	mask, _, _ := procGetLogicalDrives.Call()
	if mask == 0 {
		return nil
	}
	var drives []string
	for i := 0; i < 26; i++ {
		if mask&(1<<uint(i)) != 0 {
			root := string(rune('A'+i)) + ":\\"
			dt, _, _ := procGetDriveTypeW.Call(uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr(root))))
			if dt == 3 { // DRIVE_FIXED
				drives = append(drives, root)
			}
		}
	}
	return drives
}

// superviseWatch 监督协程：监听断掉后重建（退避 1s→2s→...→30s 封顶）
func superviseWatch(drive string, ping chan<- struct{}) {
	backoff := time.Second
	for {
		err := watchRecycleBin(drive, ping)
		log.Printf("监听 %s $Recycle.Bin 退出: %v，%v 后重建", drive, err, backoff)
		time.Sleep(backoff)
		if backoff < 30*time.Second {
			backoff *= 2
		}
	}
}

// watchRecycleBin 阻塞监听单个盘的回收站子树，收到 $I 变更即向 ping 发信号。
// 返回 error 表示监听已中断。
func watchRecycleBin(drive string, ping chan<- struct{}) error {
	dir := drive + `$Recycle.Bin`
	// 若该盘无 $Recycle.Bin（部分 U 盘/新盘），直接退让给兜底轮询
	if h, err := tryOpenDir(dir); err != nil {
		return fmt.Errorf("打开目录失败: %w", err)
	} else {
		defer syscall.CloseHandle(h)
		return readChanges(h, ping)
	}
}

func tryOpenDir(path string) (syscall.Handle, error) {
	const (
		FILE_LIST_DIRECTORY     = 0x1
		FILE_SHARE_READ         = 0x1
		FILE_SHARE_WRITE        = 0x2
		FILE_SHARE_DELETE       = 0x4
		OPEN_EXISTING           = 3
		FILE_FLAG_BACKUP_SEMANTICS = 0x02000000
	)
	h, _, callErr := procCreateFileW.Call(
		uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr(path))),
		FILE_LIST_DIRECTORY,
		FILE_SHARE_READ|FILE_SHARE_WRITE|FILE_SHARE_DELETE,
		0, // security attrs
		OPEN_EXISTING,
		FILE_FLAG_BACKUP_SEMANTICS,
		0,
	)
	if h == uintptr(syscall.InvalidHandle) {
		return 0, callErr
	}
	return syscall.Handle(h), nil
}

// readChanges 循环读目录变更，解析 FILE_NOTIFY_INFORMATION
func readChanges(h syscall.Handle, ping chan<- struct{}) error {
	const (
		FILE_NOTIFY_CHANGE_FILE_NAME = 0x1
		FILE_NOTIFY_CHANGE_DIR_NAME  = 0x2
		FILE_ACTION_ADDED            = 0x1
		FILE_ACTION_REMOVED          = 0x2
	)
	buf := make([]byte, watchBufferLen)
	var bytesReturned uint32
	for {
		r1, _, callErr := procReadDirectoryChangesW.Call(
			uintptr(h),
			uintptr(unsafe.Pointer(&buf[0])),
			uintptr(len(buf)),
			1, // watchSubtree：含各用户 SID 子目录
			FILE_NOTIFY_CHANGE_FILE_NAME|FILE_NOTIFY_CHANGE_DIR_NAME,
			uintptr(unsafe.Pointer(&bytesReturned)),
			0, 0, // overlapped：同步阻塞模式
		)
		if r1 == 0 || bytesReturned == 0 {
			return callErr
		}
		if hasRecycleMetaChange(buf[:bytesReturned]) {
			select {
			case ping <- struct{}{}:
			default: // 已有 pending 信号，合并
			}
		}
	}
}

// hasRecycleMetaChange 解析 FILE_NOTIFY_INFORMATION 链，
// 只关心 $I 开头的元数据文件（文件进/出回收站的标记）
func hasRecycleMetaChange(b []byte) bool {
	const (
		FILE_ACTION_ADDED   = 0x1
		FILE_ACTION_REMOVED = 0x2
	)
	offset := 0
	for {
		if offset+16 > len(b) {
			return false
		}
		next := *(*uint32)(unsafe.Pointer(&b[offset]))
		action := *(*uint32)(unsafe.Pointer(&b[offset+4]))
		nameLen := int(*(*uint32)(unsafe.Pointer(&b[offset+8]))) / 2
		if offset+12+nameLen*2 > len(b) {
			return false
		}
		name := string(utf16.Decode(
			(*[1 << 15]uint16)(unsafe.Pointer(&b[offset+12]))[:nameLen:nameLen],
		))
		// $I 元数据文件变更（如 $I8K3AB.tmp）；SID 目录名不匹配自动跳过
		if action == FILE_ACTION_ADDED || action == FILE_ACTION_REMOVED {
			base := filepath.Base(name)
			if strings.HasPrefix(strings.ToUpper(base), "$I") {
				return true
			}
		}
		if next == 0 {
			return false
		}
		offset += int(next)
	}
}
