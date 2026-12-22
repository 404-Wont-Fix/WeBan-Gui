//go:build gui && !windows

package entry

// wantGUIByConsole 在 macOS / Linux 上用「标准输入是不是终端」判断：
// 从 Finder 双击、launchd 启动时没有终端；从 shell 启动时是终端。
func wantGUIByConsole() bool {
	return !interactiveTerminal()
}

// hideConsole 在非 Windows 平台没有需要隐藏的控制台。
func hideConsole() {}
