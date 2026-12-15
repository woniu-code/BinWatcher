//go:build windows

// version.go — 版本号单一真相源
// 发版时只改这里的 appVersion；build.ps1 / release.yml 提取后传给
// go-winres（PE 版本资源）与托盘菜单。git tag 需与之对齐（发布真相源）。
package main

var appVersion = "0.5.0"
