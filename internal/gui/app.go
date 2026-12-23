//go:build gui

// Package gui 是 Wails v3 图形界面外壳。
package gui

import (
	"embed"
	"fmt"
	"os"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/hangone/WeBan/internal/app"
	"github.com/hangone/WeBan/internal/config"
	"github.com/hangone/WeBan/internal/paths"
)

//go:embed assets
var assets embed.FS

// Run 启动图形界面。返回错误时调用方应回退到终端界面。
func Run(cli config.CLI) error {
	if err := app.Prepare(cli); err != nil {
		return fmt.Errorf("初始化数据目录失败: %w", err)
	}
	// 首次运行判定：数据目录（默认程序目录）里还没有已释放的 config.toml。
	// 先只建目录、不释放模板，保证向导完成前该文件始终不存在。
	firstRun := false
	if _, err := os.Stat(paths.ConfigPath); err != nil && os.IsNotExist(err) {
		firstRun = true
	}
	if firstRun {
		if err := app.EnsureDirs(); err != nil {
			return fmt.Errorf("初始化数据目录失败: %w", err)
		}
	} else if _, err := app.EnsureData(); err != nil {
		// 非首次运行释放/补齐目录，用户打开界面就能直接编辑。
		return fmt.Errorf("初始化配置文件失败: %w", err)
	}
	// 默认隐藏控制台；只有配置里开启 debug 才显示并输出日志。
	debug := false
	if file, err := config.Load(paths.ConfigPath); err == nil {
		debug = config.AsBool(config.Get(nil, file.Settings, "debug", false))
	}
	setConsoleVisible(debug)
	svc := NewService(cli, firstRun)
	app := application.New(application.Options{
		Name:        "WeBan",
		Description: "WeBan 学习自动化",
		Services:    []application.Service{application.NewService(svc)},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: "com.hangone.weban",
		},
	})
	svc.attach(app)

	win := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:             "main",
		Title:            "WeBan",
		Width:            1100,
		Height:           760,
		MinWidth:         900,
		MinHeight:        620,
		Frameless:        true,
		BackgroundType:   application.BackgroundTypeTranslucent,
		BackgroundColour: application.NewRGBA(0, 0, 0, 0),
		Mac: application.MacWindow{
			TitleBar:                application.MacTitleBarHiddenInset,
			InvisibleTitleBarHeight: 44,
			Backdrop:                application.MacBackdropTranslucent,
		},
		Windows: application.WindowsWindow{
			BackdropType:                      application.Mica,
			DisableFramelessWindowDecorations: false,
			WebView2CompositionHosting:        true,
		},
	})
	win.Center()
	win.Show()

	if err := app.Run(); err != nil {
		return fmt.Errorf("图形界面启动失败: %w", err)
	}
	return nil
}
