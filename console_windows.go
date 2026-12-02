//go:build windows

package main

import (
	"os"
	"syscall"
)

const (
	attachParentProcess = 0xFFFFFFFF
	consoleCodePageUTF8 = 65001
)

var (
	kernel32               = syscall.NewLazyDLL("kernel32.dll")
	procAttachConsole      = kernel32.NewProc("AttachConsole")
	procAllocConsole       = kernel32.NewProc("AllocConsole")
	procGetConsoleWindow   = kernel32.NewProc("GetConsoleWindow")
	procSetConsoleOutputCP = kernel32.NewProc("SetConsoleOutputCP")
	procSetConsoleCP       = kernel32.NewProc("SetConsoleCP")
)

// ensureConsole 让 GUI 子系统程序在命令行模式下也能输出。
// 当标准输出已被重定向到管道或文件时保持原样，避免给 GUI 子进程弹出控制台。
func ensureConsole() {
	if os.Getenv("GODINGTALK_NO_CONSOLE") == "1" {
		return
	}
	if fi, err := os.Stdout.Stat(); err == nil && fi.Mode()&os.ModeCharDevice == 0 {
		return
	}

	if hwnd, _, _ := procGetConsoleWindow.Call(); hwnd == 0 {
		if ok, _, _ := procAttachConsole.Call(attachParentProcess); ok == 0 {
			procAllocConsole.Call()
		}
	}

	procSetConsoleOutputCP.Call(consoleCodePageUTF8)
	procSetConsoleCP.Call(consoleCodePageUTF8)

	if out, err := os.OpenFile("CONOUT$", os.O_WRONLY, 0); err == nil {
		os.Stdout = out
		os.Stderr = out
	}
	if in, err := os.OpenFile("CONIN$", os.O_RDONLY, 0); err == nil {
		os.Stdin = in
	}
}
