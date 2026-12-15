//go:build windows

package main

// guardian_test.go — M6 嵌入资产与定位辅助测试（不弹窗不依赖桌面状态）

import (
	"bytes"
	"image"
	"image/png"
	"testing"
)

func TestGuardianFramesDecode(t *testing.T) {
	charNames := []string{"sleep0", "sleep1", "alert0", "alert1", "alert2", "peek0", "peek1"}
	for _, n := range charNames {
		raw, err := guardianFS.ReadFile("assets/guardian/char_" + n + ".png")
		if err != nil {
			t.Fatalf("读取 char_%s: %v", n, err)
		}
		img, err := png.Decode(bytes.NewReader(raw))
		if err != nil {
			t.Fatalf("解码 char_%s: %v", n, err)
		}
		if img.Bounds().Dx() != gCanvas || img.Bounds().Dy() != gCanvas {
			t.Errorf("char_%s 尺寸 %dx%d，期望 %dx%d", n, img.Bounds().Dx(), img.Bounds().Dy(), gCanvas, gCanvas)
		}
		if gray, ok := img.(*image.NRGBA); ok && hasOpaquePixel(gray) == false {
			t.Errorf("char_%s 全透明（无角色像素）", n)
		}
	}
	for _, n := range []string{"full_zh", "full_en", "caution_zh", "caution_en"} {
		raw, err := guardianFS.ReadFile("assets/guardian/bubble_" + n + ".png")
		if err != nil {
			t.Fatalf("读取 bubble_%s: %v", n, err)
		}
		img, err := png.Decode(bytes.NewReader(raw))
		if err != nil {
			t.Fatalf("解码 bubble_%s: %v", n, err)
		}
		if img.Bounds().Dx() != gCanvas || img.Bounds().Dy() != gCanvas {
			t.Errorf("bubble_%s 尺寸 %dx%d", n, img.Bounds().Dx(), img.Bounds().Dy())
		}
	}
}

func hasOpaquePixel(img *image.NRGBA) bool {
	for i := 3; i < len(img.Pix); i += 4 {
		if img.Pix[i] > 0 {
			return true
		}
	}
	return false
}

func TestKnockWavHeader(t *testing.T) {
	raw, err := guardianFS.ReadFile("assets/guardian/knock.wav")
	if err != nil {
		t.Fatalf("读取 knock.wav: %v", err)
	}
	if len(raw) < 44 || string(raw[0:4]) != "RIFF" || string(raw[8:12]) != "WAVE" {
		t.Fatalf("knock.wav 头非法: len=%d", len(raw))
	}
}

func TestRecycleBinNameMatch(t *testing.T) {
	for _, good := range []string{"回收站", "Recycle Bin", "recycle bin ", "ごみ箱"} {
		if !isRecycleBinName(good) {
			t.Errorf("应匹配: %q", good)
		}
	}
	for _, bad := range []string{"此电脑", "This PC", "", "网络", "我的文档"} {
		if isRecycleBinName(bad) {
			t.Errorf("不应匹配: %q", bad)
		}
	}
}
