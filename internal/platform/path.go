// Package platform 提供跨平台（含 WSL）路径规范化能力。
package platform

import (
	"os"
	"runtime"
	"strings"
)

// IsWSL 检测是否运行在 WSL 环境中。
func IsWSL() bool {
	// 检测 WSL 特有的文件
	if _, err := os.Stat("/proc/sys/fs/binfmt_misc/WSLInterop"); err == nil {
		return true
	}

	// 检测 WSL 版本文件
	if content, err := os.ReadFile("/proc/version"); err == nil {
		if strings.Contains(strings.ToLower(string(content)), "microsoft") {
			return true
		}
	}

	return false
}

// NormalizeForRuntime 根据当前运行环境规范化路径。
func NormalizeForRuntime(path string) string {
	return NormalizeForTarget(path, runtime.GOOS, IsWSL())
}

// NormalizeForTarget 按目标平台（以及是否处于 WSL）转换路径格式。
func NormalizeForTarget(path string, goos string, inWSL bool) string {
	switch goos {
	case "linux":
		if inWSL && isWindowsPath(path) {
			return convertWindowsPathToWSL(path)
		}
	case "windows":
		if isWSLPath(path) {
			return convertWSLPathToWindows(path)
		}
	}
	return path
}

// convertWindowsPathToWSL 将 Windows 路径转换为 WSL 路径。
func convertWindowsPathToWSL(windowsPath string) string {
	// 移除 Windows 路径中的转义反斜杠
	cleanPath := strings.ReplaceAll(windowsPath, `\`, "/")

	// 匹配 Windows 驱动器路径（如 C:/Users/...）
	if len(cleanPath) >= 2 && cleanPath[1] == ':' {
		driveLetter := strings.ToLower(string(cleanPath[0]))
		return "/mnt/" + driveLetter + cleanPath[2:]
	}

	return cleanPath
}

// convertWSLPathToWindows 将 WSL 路径转换为 Windows 路径。
func convertWSLPathToWindows(wslPath string) string {
	// 匹配 WSL 路径格式（如 /mnt/c/Users/...）
	if strings.HasPrefix(wslPath, "/mnt/") && len(wslPath) > 5 {
		driveLetter := string(wslPath[5])
		windowsPath := strings.ToUpper(driveLetter) + ":" + wslPath[6:]
		return strings.ReplaceAll(windowsPath, "/", `\`)
	}

	return wslPath
}

func isWindowsPath(path string) bool {
	return strings.Contains(path, `\`) || (len(path) >= 2 && path[1] == ':')
}

func isWSLPath(path string) bool {
	return strings.HasPrefix(path, "/mnt/") && len(path) > len("/mnt/x/")
}
