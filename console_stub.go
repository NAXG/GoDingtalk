//go:build !windows

package main

// ensureConsole 在非 Windows 平台无需处理控制台。
func ensureConsole() {}
