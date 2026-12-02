//go:build !windows

package main

import "fmt"

// runGUI 在非 Windows 平台提供占位实现，保持单二进制跨平台构建。
func runGUI(configPath string) error {
	return fmt.Errorf("图形界面仅支持 Windows，请使用命令行参数运行")
}
