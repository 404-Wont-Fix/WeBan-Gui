//go:build !gui

package entry

import (
	"os"

	"github.com/hangone/WeBan/internal/config"
)

// Run 是没有图形界面时（Docker、CI、纯 Go 构建）的入口：
// 交互终端走 TUI，其余走纯文本。
func Run() {
	if isServiceMode() || wantsHelp(os.Args[1:]) {
		runDefault()
		return
	}
	if forcedMode(os.Args[1:]) == "cli" {
		runDefault()
		return
	}
	cli, err := config.Parse(os.Args[1:])
	if err != nil {
		// 参数错误或 --help 交给纯文本入口统一处理和退出。
		runDefault()
		return
	}
	runInteractive(cli)
}
