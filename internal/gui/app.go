//go:build gui

// Package gui 是 Wails v3 图形界面外壳。
package gui

import (
	"embed"
	"fmt"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/hangone/WeBan/internal/app"
	"github.com/hangone/WeBan/internal/config"
)

//go:embed assets
var assets embed.FS

// Run 启动图形界面。返回错误时调用方应回退到终端界面。
func Run(cli config.CLI) error {
	if err := app.Prepare(cli); err != nil {
		return fmt.Errorf("初始化数据目录失败: %w", err)
	}
	// 首启释放配置文件，用户打开界面就能直接编辑，而不是等第一次运行后才生成。
	if _, err := app.EnsureData(); err != nil {
		return fmt.Errorf("初始化配置文件失败: %w", err)
	}
	svc := NewService(cli)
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
