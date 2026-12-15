package main

// config.go — config.json 加载/保存（exe 同目录，绿色软件惯例）
// 首次启动不存在 → 自动生成默认文件；解析失败 → 用默认值不崩溃、不重写用户文件

import (
	"encoding/json"
	"log"
	"os"
	"path/filepath"
)

// Config M3 配置项（M5 语言 / M6 看门人）
type Config struct {
	MaxItems     int64   `json:"max_items"`
	MaxBytesGB   float64 `json:"max_bytes_gb"`
	AutoClean    bool    `json:"auto_clean"`
	AutoStart    bool    `json:"auto_start"`
	Lang         string  `json:"lang"`         // auto | zh | en
	Guardian     bool    `json:"guardian"`     // 桌面看门人（天兵），默认关
	GuardianSize int     `json:"guardian_size"` // 天兵像素高度；0=自动（跟随回收站图标，Win11 尺寸消息受限时不响应）
}

var defaultConfig = Config{
	MaxItems:   5000,
	MaxBytesGB: 1.0,
	AutoClean:  false,
	AutoStart:  false,
	Lang:       "auto",
	Guardian:   false,
}

func configPath() string {
	exe, err := os.Executable()
	if err != nil {
		return "config.json" // 极端情况退化为工作目录
	}
	return filepath.Join(filepath.Dir(exe), "config.json")
}

// LoadConfig 读取配置，带字段兜底
func LoadConfig() Config {
	data, err := os.ReadFile(configPath())
	if err != nil {
		if os.IsNotExist(err) {
			if err := SaveConfig(defaultConfig); err != nil {
				log.Println("生成默认配置失败:", err)
			} else {
				log.Println("已生成默认配置:", configPath())
			}
		} else {
			log.Println("读取配置失败:", err)
		}
		return defaultConfig
	}
	cfg := defaultConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		log.Println("config.json 解析失败，使用默认值:", err)
		return defaultConfig
	}
	if cfg.MaxItems <= 0 {
		cfg.MaxItems = defaultConfig.MaxItems
	}
	if cfg.MaxBytesGB <= 0 {
		cfg.MaxBytesGB = defaultConfig.MaxBytesGB
	}
	switch cfg.Lang {
	case "", string(LangAuto): // 缺字段/空值 → auto（默认值兜底）
		cfg.Lang = string(LangAuto)
	case string(LangZh), string(LangEn):
		// 合法，保留
	default:
		log.Println("config.json lang 非法，回退 auto:", cfg.Lang)
		cfg.Lang = string(LangAuto)
	}
	return cfg
}

// SaveConfig 写回配置（菜单勾选自动清空/开机自启时调用）
func SaveConfig(c Config) error {
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(configPath(), data, 0644)
}

// Thresholds 由配置换算阈值
func (c Config) Thresholds() Thresholds {
	return Thresholds{
		MaxItems: c.MaxItems,
		MaxBytes: int64(c.MaxBytesGB * (1 << 30)),
	}
}
