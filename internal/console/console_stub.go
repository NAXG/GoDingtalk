//go:build !windows

package console

// Ensure 在非 Windows 平台无需处理控制台。
func Ensure() {}
