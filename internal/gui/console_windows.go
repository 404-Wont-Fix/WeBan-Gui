//go:build gui && windows

package gui

import (
	"os"
	"syscall"
	"unsafe"

	"github.com/hangone/WeBan/internal/term"
)

var (
	kernel32             = syscall.NewLazyDLL("kernel32.dll")
	user32               = syscall.NewLazyDLL("user32.dll")
	procGetConsoleWindow = kernel32.NewProc("GetConsoleWindow")
	procAllocConsole     = kernel32.NewProc("AllocConsole")
	procFreeConsole      = kernel32.NewProc("FreeConsole")
	procSetConsoleTitle  = kernel32.NewProc("SetConsoleTitleW")
	procShowWindow       = user32.NewProc("ShowWindow")
)

const swShow = 5

// setConsoleVisible 控制调试控制台：默认已由 entry 释放；
// 开启调试时重新分配，关闭时隐藏。
func setConsoleVisible(visible bool) {
	hwnd, _, _ := procGetConsoleWindow.Call()
	if !visible {
		if hwnd != 0 {
			procFreeConsole.Call()
		}
		return
	}
	if hwnd == 0 {
		if ok, _, _ := procAllocConsole.Call(); ok == 0 {
			return
		}
		rebindConsole()
		hwnd, _, _ = procGetConsoleWindow.Call()
		if hwnd == 0 {
			return
		}
	}
	procShowWindow.Call(hwnd, swShow)
}

func rebindConsole() {
	if f, err := os.OpenFile("CONOUT$", os.O_WRONLY, 0); err == nil {
		os.Stdout = f
		term.SetStdout(f)
	}
	if f, err := os.OpenFile("CONIN$", os.O_RDONLY, 0); err == nil {
		os.Stdin = f
	}
	if title, err := syscall.UTF16PtrFromString("WeBan 调试日志"); err == nil {
		procSetConsoleTitle.Call(uintptr(unsafe.Pointer(title)))
	}
}
