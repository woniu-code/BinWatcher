package main

import "testing"

// 验证三态流转 + 滞回 + 告警只弹一次
func TestStateMachine(t *testing.T) {
	tt := DefaultThresholds // 5000 个 / 1GB
	gb := float64(1 << 30)  // 运行时值，便于小数比例转 int64
	cases := []struct {
		name      string
		items     int64
		size      int64
		wantLevel Level
		wantFire  bool
	}{
		{"空回收站", 0, 0, LevelNormal, false},
		{"少量文件", 100, 100 * 1024, LevelNormal, false},
		{"刚好过半", 2500, 2500 * 1024, LevelCaution, false},
		{"刚达标", 5000, 5000 * 1024, LevelAlert, true},
		{"持续超限不重复弹", 6000, 6000 * 1024, LevelAlert, false},
		{"滞回带不回落", 2200, 2200 * 1024, LevelAlert, false}, // r=0.44 ∈ [0.4,0.5) 保持告警
		{"回落到正常", 1500, 1500 * 1024, LevelNormal, false},   // r=0.30 < 0.4
		{"回落后再告警需重新弹", 5000, 5000 * 1024, LevelAlert, true},
		{"大小达标同样触发", 100, int64(gb * 0.9), LevelAlert, false}, // 前一步已在告警态，不重复弹
	}
	sm := NewStateMachine()
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			gotLevel, gotFire := sm.Update(c.items, c.size, tt)
			if gotLevel != c.wantLevel {
				t.Errorf("level = %v, want %v", gotLevel, c.wantLevel)
			}
			if gotFire != c.wantFire {
				t.Errorf("fire = %v, want %v", gotFire, c.wantFire)
			}
		})
	}
}

// 验证大小阈值滞回：清空后必须降到 40% 以下才能重新武装
func TestHysteresisBySize(t *testing.T) {
	tt := DefaultThresholds
	gb := float64(1 << 30)
	sm := NewStateMachine()
	if lvl, fire := sm.Update(0, int64(gb), tt); lvl != LevelAlert || !fire {
		t.Fatalf("1GB 应直接告警: level=%v fire=%v", lvl, fire)
	}
	if lvl, _ := sm.Update(0, int64(gb*0.45), tt); lvl != LevelAlert {
		t.Fatalf("0.45GB 滞回带应保持告警, got %v", lvl)
	}
	if lvl, _ := sm.Update(0, int64(gb*0.35), tt); lvl != LevelNormal {
		t.Fatalf("0.35GB 应回落正常, got %v", lvl)
	}
}
