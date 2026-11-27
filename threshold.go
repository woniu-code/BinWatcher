package main

// threshold.go — 阈值状态机（纯函数逻辑，无任何 Win32 依赖，可独立测试）
//
// 状态流转（含滞回，防止阈值边界反复弹通知）：
//   正常 →(r>=0.5)→ 预警 →(r>=1.0)→ 告警[弹一次 Toast]
//   告警/预警 →(r<0.4)→ 正常（滞回带 0.4~0.5 保持原状态）
// r = max(数量/数量阈值, 大小/大小阈值)

import "math"

// Thresholds 阈值配置。M2 为内置默认值，M3 交给 config.json。
type Thresholds struct {
	MaxItems int64 // 数量阈值（个）
	MaxBytes int64 // 大小阈值（字节）
}

// DefaultThresholds 默认阈值：5000 个 或 1 GB（任一达标即触发）
var DefaultThresholds = Thresholds{
	MaxItems: 5000,
	MaxBytes: 1 << 30,
}

// Level 托盘三态
type Level int

const (
	LevelNormal  Level = iota // 正常（琥珀盖）
	LevelCaution              // 预警 ≥50%（黄盖）
	LevelAlert                // 告警 ≥100%（红盖+感叹号）
)

const (
	cautionRatio = 0.5 // 预警线
	resumeRatio  = 0.4 // 滞回回落线
)

// ratio 当前占用相对阈值的比例（取数量/大小中较大者）。
func ratio(items, size int64, t Thresholds) float64 {
	ri, rs := 0.0, 0.0
	if t.MaxItems > 0 {
		ri = float64(items) / float64(t.MaxItems)
	}
	if t.MaxBytes > 0 {
		rs = float64(size) / float64(t.MaxBytes)
	}
	return math.Max(ri, rs)
}

// StateMachine 三态状态机，跨刷新保持状态。
type StateMachine struct {
	level Level
}

func NewStateMachine() *StateMachine { return &StateMachine{level: LevelNormal} }

// Update 喂入最新查询结果，返回新状态与是否需要弹告警通知
//（仅"非告警 → 告警"跃迁瞬间返回 true，其余情况不重复弹）。
func (sm *StateMachine) Update(items, size int64, t Thresholds) (Level, bool) {
	r := ratio(items, size, t)
	prev := sm.level
	var next Level
	fire := false

	switch {
	case r >= 1.0:
		next = LevelAlert
		fire = prev != LevelAlert
	case r >= cautionRatio && prev == LevelAlert:
		next = LevelAlert // 滞回：告警态需回落到 0.4 以下才退出
	case r >= cautionRatio:
		next = LevelCaution
	case r < resumeRatio:
		next = LevelNormal
	default: // 0.4 ≤ r < 0.5：滞回带，保持原状态
		next = prev
	}

	sm.level = next
	return next, fire
}
