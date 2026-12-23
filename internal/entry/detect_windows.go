//go:build gui && windows

package entry

import (
	"syscall"
	"unsafe"
)

var (
	kernel32                  = syscall.NewLazyDLL("kernel32.dll")
	procGetConsoleProcessList = kernel32.NewProc("GetConsoleProcessList")
	procFreeConsole           = kernel32.NewProc("FreeConsole")
)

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

// hideConsole 释放程序自建的控制台，避免 GUI 启动时残留黑色终端窗口。
// 不能只 ShowWindow：窗口仍在任务栏/进程中，且调试模式重新分配时容易冲突。
func hideConsole() {
	procFreeConsole.Call()
}
