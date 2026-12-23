//go:build gui

package entry

import (
	"fmt"
	"os"

	"github.com/hangone/WeBan/internal/config"
	"github.com/hangone/WeBan/internal/gui"
)

// Run 是有图形界面时的入口：双击启动 GUI，终端启动走 TUI / 纯文本。
func Run() {
	if isServiceMode() || wantsHelp(os.Args[1:]) {
		runDefault()
		return
	}
	mode := forcedMode(os.Args[1:])
	if mode == "cli" {
		runDefault()
		return
	}
	cli, err := config.Parse(os.Args[1:])
	if err != nil {
		runDefault()
		return
	}
	if mode == "tui" || (mode == "" && !wantGUIByConsole()) {
		runInteractive(cli)
		return
	}
	// 只隐藏由双击创建的自有控制台，避免把用户所在终端窗口一起隐藏。
	if wantGUIByConsole() {
		hideConsole()
	}
	if err := gui.Run(cli); err != nil {
		fmt.Fprintln(os.Stderr, err)
		runInteractive(cli)
	}
}
