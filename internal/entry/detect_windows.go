//go:build gui && windows

package entry

import (
	"syscall"
	"unsafe"
)

var (
	kernel32                  = syscall.NewLazyDLL("kernel32.dll")
	user32                    = syscall.NewLazyDLL("user32.dll")
	procGetConsoleProcessList = kernel32.NewProc("GetConsoleProcessList")
	procGetConsoleWindow      = kernel32.NewProc("GetConsoleWindow")
	procShowWindow            = user32.NewProc("ShowWindow")
)

const swHide = 0

// wantGUIByConsole 判断控制台是不是程序自己新建的：
// 双击时 Explorer 启动控制台子系统程序会新建一个只属于自己的控制台（数量为 1），
// 从 cmd / PowerShell / Windows Terminal 启动时父进程也在同一个控制台（数量 > 1）。
func wantGUIByConsole() bool {
	return consoleProcessCount() <= 1
}

func consoleProcessCount() int {
	var list [4]uint32
	n, _, _ := procGetConsoleProcessList.Call(
		uintptr(unsafe.Pointer(&list[0])),
		uintptr(len(list)),
	)
	return int(n)
}

// hideConsole 隐藏控制台窗口，GUI 模式下避免黑色窗口残留。
func hideConsole() {
	hwnd, _, _ := procGetConsoleWindow.Call()
	if hwnd == 0 {
		return
	}
	procShowWindow.Call(hwnd, swHide)
}
