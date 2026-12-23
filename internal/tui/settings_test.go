package tui

import (
	"os"
	"path/filepath"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/hangone/WeBan/internal/config"
	"github.com/hangone/WeBan/internal/paths"
)

func TestSettingsKeyOpensAndSaves(t *testing.T) {
	dir := t.TempDir()
	old := paths.ConfigPath
	paths.ConfigPath = filepath.Join(dir, "config.toml")
	t.Cleanup(func() { paths.ConfigPath = old })
	if err := os.WriteFile(paths.ConfigPath, []byte("[settings]\nexam_mode = \"true\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	m := newModel(newRuntime(config.CLI{}))
	m.width, m.height = 120, 40
	if _, _ = m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'s'}}); !m.settingsOn {
		t.Fatal("按 s 后应打开设置页")
	}
	if m.settings.form.ExamMode != "true" {
		t.Fatalf("设置页未读取配置: %q", m.settings.form.ExamMode)
	}

	// 修改学习模式：false -> true -> force
	m.settings.cursor = 0
	if _, _ = m.handleSettingsKey(tea.KeyMsg{Type: tea.KeyRight}); m.settings.form.StudyMode == "" {
		t.Fatal("学习模式未切换")
	}
	m.settings.form.Debug = true
	m.saveSettings()
	if m.settings.status == "" {
		t.Fatal("保存后应有状态提示")
	}

	reloaded, err := config.Load(paths.ConfigPath)
	if err != nil {
		t.Fatal(err)
	}
	if got := config.AsText(reloaded.Settings["debug"]); got != "True" && got != "true" {
		t.Fatalf("debug 未写入: %q", got)
	}
}
