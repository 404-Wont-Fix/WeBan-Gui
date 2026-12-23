//go:build gui && !windows

package gui

// setConsoleVisible 在非 Windows 平台没有独立控制台窗口需要切换。
func setConsoleVisible(visible bool) {}
