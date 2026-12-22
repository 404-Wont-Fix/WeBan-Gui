// Package entry 决定这次启动用哪种界面：图形界面、终端 TUI 还是纯文本。
package entry

import (
	"fmt"
	"os"

	"github.com/hangone/WeBan/internal/app"
	"github.com/hangone/WeBan/internal/config"
	"github.com/hangone/WeBan/internal/server"
	"github.com/hangone/WeBan/internal/tui"
)

// runInteractive 在交互终端里启动 TUI，否则回退纯文本。
func runInteractive(cli config.CLI) {
	if isServiceMode() || !interactiveTerminal() {
		runDefault()
		return
	}
	os.Exit(tui.Run(cli))
}

// runDefault 是纯文本路径：Docker / 服务端 / 重定向 / --help 都走这里。
func runDefault() {
	switch os.Getenv("WB_IMAGE_MODE") {
	case "server":
		if !wantsHelp(os.Args[1:]) {
			if err := server.StartObscura(); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
		}
		os.Exit(server.Main(os.Args[1:]))
	case "all":
		if !wantsHelp(os.Args[1:]) {
			if err := server.StartObscura(); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
		}
		app.Main()
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "server" {
		os.Exit(server.Main(os.Args[2:]))
	}
	app.Main()
}

func wantsHelp(args []string) bool {
	for _, a := range args {
		if a == "-h" || a == "--help" {
			return true
		}
	}
	return false
}

// isServiceMode 判断是否必须走纯文本：服务端模式或容器环境。
func isServiceMode() bool {
	if os.Getenv("WB_IMAGE_MODE") != "" {
		return true
	}
	if len(os.Args) > 1 && os.Args[1] == "server" {
		return true
	}
	switch env := envLower("ENVIRONMENT"); env {
	case "docker", "container":
		return true
	}
	return false
}

// interactiveTerminal 要求 stdin 与 stdout 都是终端，才适合全屏 TUI。
func interactiveTerminal() bool {
	return isCharDevice(os.Stdin) && isCharDevice(os.Stdout)
}

func isCharDevice(f *os.File) bool {
	if f == nil {
		return false
	}
	st, err := f.Stat()
	if err != nil {
		return false
	}
	return st.Mode()&os.ModeCharDevice != 0
}

func envLower(key string) string {
	v := os.Getenv(key)
	out := make([]byte, 0, len(v))
	for i := 0; i < len(v); i++ {
		c := v[i]
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		out = append(out, c)
	}
	return string(out)
}

// forcedMode 解析 --gui / --tui / --cli 与 WB_GUI。
// 返回 "gui"、"tui"、"cli" 或空字符串表示未指定。
func forcedMode(args []string) string {
	for _, a := range args {
		switch a {
		case "--gui":
			return "gui"
		case "--tui":
			return "tui"
		case "--cli":
			return "cli"
		}
	}
	switch envLower("WB_GUI") {
	case "1", "true", "yes", "on":
		return "gui"
	case "0", "false", "no", "off":
		return "cli"
	}
	return ""
}
