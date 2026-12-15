//go:build windows

package main

// i18n_test.go — 字符串表完整性：zh/en key 集合必须完全一致（防漏翻译）

import "testing"

func TestI18nKeyParity(t *testing.T) {
	zh, en := msgTable[LangZh], msgTable[LangEn]
	if len(zh) == 0 || len(en) == 0 {
		t.Fatal("字符串表为空")
	}
	for k := range zh {
		if _, ok := en[k]; !ok {
			t.Errorf("en 缺少 key: %s", k)
		}
	}
	for k := range en {
		if _, ok := zh[k]; !ok {
			t.Errorf("zh 缺少 key: %s", k)
		}
	}
}

func TestI18nFormatVerbs(t *testing.T) {
	// 带 % 占位的 key 两语言动词序列必须一致（防止 Sprintf 参数错位）
	verbs := func(s string) string {
		var out []byte
		for i := 0; i < len(s)-1; i++ {
			if s[i] == '%' && s[i+1] != '%' {
				out = append(out, s[i+1])
			}
		}
		return string(out)
	}
	for k := range msgTable[LangZh] {
		zv, ev := verbs(msgTable[LangZh][k]), verbs(msgTable[LangEn][k])
		if zv != ev {
			t.Errorf("key %s 格式动词不一致: zh=%q en=%q", k, zv, ev)
		}
	}
}

func TestDetectSystemLang(t *testing.T) {
	if l := detectSystemLang(); l != LangZh && l != LangEn {
		t.Errorf("detectSystemLang 返回非法值: %v", l)
	}
}
