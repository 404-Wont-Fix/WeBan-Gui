package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/hangone/WeBan/internal/app"
	"github.com/hangone/WeBan/internal/config"
	"github.com/hangone/WeBan/internal/logx"
)

func TestModelRendersAccountsAndLogs(t *testing.T) {
	rt := newRuntime(config.CLI{})
	m := newModel(rt)
	m.width, m.height = 100, 30
	m.resize()

	_, _ = m.Update(accountMsg(app.AccountStatus{Name: "24220334392", State: app.StateStudy}))
	_, _ = m.Update(progressMsg(app.Progress{Name: "24220334392", Done: 59, Need: 65}))
	_, _ = m.Update(logMsg(logx.Entry{Level: "INFO", Account: "24220334392", Message: "等待学习时长 26s"}))

	view := m.View()
	for _, want := range []string{"24220334392", "学习中", "59/65", "等待学习时长 26s"} {
		if !strings.Contains(view, want) {
			t.Fatalf("view missing %q:\n%s", want, view)
		}
	}
	if lines := strings.Count(view, "\n") + 1; lines > m.height {
		t.Fatalf("view has %d lines, terminal height %d:\n%s", lines, m.height, view)
	}
}

func TestModelEmptyStateFitsHeight(t *testing.T) {
	rt := newRuntime(config.CLI{})
	m := newModel(rt)
	m.width, m.height = 80, 24
	m.resize()
	_, _ = m.Update(runDoneMsg(nil))
	view := m.View()
	if lines := strings.Count(view, "\n") + 1; lines > m.height {
		t.Fatalf("view has %d lines, terminal height %d:\n%s", lines, m.height, view)
	}
	if !strings.Contains(view, "WeBan") {
		t.Fatalf("title missing:\n%s", view)
	}
}

func TestModelPromptFlow(t *testing.T) {
	rt := newRuntime(config.CLI{})
	m := newModel(rt)
	m.width, m.height = 100, 30
	m.resize()

	req := promptRequest{message: "请输入验证码", reply: make(chan string, 1)}
	_, _ = m.Update(promptMsg{req: req})
	if m.pending == nil {
		t.Fatal("pending prompt not set")
	}
	if !strings.Contains(m.View(), "请输入验证码") {
		t.Fatal("prompt message not rendered")
	}

	m.input.SetValue("abcd")
	_, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	select {
	case got := <-req.reply:
		if got != "abcd" {
			t.Fatalf("reply = %q", got)
		}
	default:
		t.Fatal("reply not delivered")
	}
	if m.pending != nil {
		t.Fatal("pending prompt not cleared")
	}
}
