// Package tui 提供 Bubble Tea 全屏终端界面。
package tui

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/hangone/WeBan/internal/app"
	"github.com/hangone/WeBan/internal/config"
	"github.com/hangone/WeBan/internal/logx"
	"github.com/hangone/WeBan/internal/version"
)

const maxLogLines = 2000

var (
	styleAccent = lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#007AFF", Dark: "#0A84FF"})
	styleOK     = lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#248A3D", Dark: "#30D158"})
	styleWarn   = lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#B25000", Dark: "#FFD60A"})
	styleErr    = lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#D70015", Dark: "#FF453A"})
	styleMuted  = lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#6E6E73", Dark: "#98989D"})
	styleTitle  = lipgloss.NewStyle().Bold(true)
	styleCard   = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.AdaptiveColor{Light: "#D2D2D7", Dark: "#3A3A3C"}).
			Padding(0, 1)
)

// 消息类型
type (
	accountMsg app.AccountStatus
	progressMsg app.Progress
	summaryMsg app.RunSummary
	logMsg     logx.Entry
	runDoneMsg error
	promptMsg  struct {
		req promptRequest
	}
)

type promptRequest struct {
	message string
	reply   chan string
}

// Runtime 连接 Bubble Tea 与 app.Session。
type Runtime struct {
	cli      config.CLI
	session  *app.Session
	program  *tea.Program
	promptCh chan promptRequest
}

func newRuntime(cli config.CLI) *Runtime {
	return &Runtime{
		cli:      cli,
		session:  app.NewSession(),
		promptCh: make(chan promptRequest),
	}
}

// Reporter 实现
func (r *Runtime) Account(s app.AccountStatus)  { r.send(accountMsg(s)) }
func (r *Runtime) Project(p app.Progress)       { r.send(progressMsg(p)) }
func (r *Runtime) Summary(s app.RunSummary)     { r.send(summaryMsg(s)) }

func (r *Runtime) send(msg tea.Msg) {
	if r.program == nil {
		return
	}
	r.program.Send(msg)
}

// Ask 实现 client.Prompter，阻塞等待界面输入。
func (r *Runtime) Ask(ctx context.Context, message string) (string, error) {
	req := promptRequest{message: message, reply: make(chan string, 1)}
	select {
	case r.promptCh <- req:
	case <-ctx.Done():
		return "", ctx.Err()
	}
	select {
	case v := <-req.reply:
		return v, nil
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

func (r *Runtime) start() {
	logx.SetConsole(false)
	remove := logx.AddHook(func(e logx.Entry) { r.send(logMsg(e)) })
	opts := app.RunOptions{CLI: r.cli, AllowPrompts: true, Prompter: r, Reporter: r}
	if err := r.session.Start(opts); err != nil {
		remove()
		r.send(runDoneMsg(err))
		return
	}
	go func() {
		for r.session.Running() {
			time.Sleep(200 * time.Millisecond)
		}
		remove()
		r.send(runDoneMsg(r.session.Err()))
	}()
}

type accountRow struct {
	name   string
	state  string
	detail string
	done   int
	need   int
}

type model struct {
	rt       *Runtime
	width    int
	height   int
	logs     []string
	viewport viewport.Model
	input    textinput.Model
	pending  *promptRequest
	filter   string
	filterOn bool
	accounts map[string]*accountRow
	order    []string
	summary  string
	running  bool
	done     bool
	errText  string
}

func newModel(rt *Runtime) *model {
	vp := viewport.New(0, 0)
	ti := textinput.New()
	ti.Placeholder = "输入答案后回车"
	ti.CharLimit = 512
	return &model{
		rt:       rt,
		viewport: vp,
		input:    ti,
		accounts: map[string]*accountRow{},
		running:  true,
	}
}

func waitPrompt(ch <-chan promptRequest) tea.Cmd {
	return func() tea.Msg {
		req, ok := <-ch
		if !ok {
			return nil
		}
		return promptMsg{req: req}
	}
}

func (m *model) Init() tea.Cmd {
	return waitPrompt(m.rt.promptCh)
}

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.resize()
		return m, nil

	case accountMsg:
		s := app.AccountStatus(msg)
		row := m.row(s.Name)
		row.state = s.State
		row.detail = s.Detail
		return m, nil

	case progressMsg:
		p := app.Progress(msg)
		row := m.row(p.Name)
		row.done, row.need = p.Done, p.Need
		return m, nil

	case summaryMsg:
		s := app.RunSummary(msg)
		m.summary = fmt.Sprintf("成功 %d · 失败 %d · 已停止 %d", s.Success, s.Failed, s.Stopped)
		return m, nil

	case logMsg:
		e := logx.Entry(msg)
		line := m.formatLog(e)
		m.logs = append(m.logs, line)
		if len(m.logs) > maxLogLines {
			m.logs = m.logs[len(m.logs)-maxLogLines:]
		}
		m.viewport.SetContent(m.filteredLogs())
		if !m.viewport.AtBottom() {
			return m, nil
		}
		m.viewport.GotoBottom()
		return m, nil

	case runDoneMsg:
		m.running = false
		m.done = true
		if err := error(msg); err != nil {
			m.errText = err.Error()
		}
		return m, nil

	case promptMsg:
		req := msg.req
		m.pending = &req
		m.input.Reset()
		m.input.Focus()
		return m, textinput.Blink

	case tea.KeyMsg:
		return m.handleKey(msg)
	}
	return m, nil
}

func (m *model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if m.pending != nil {
		switch msg.String() {
		case "enter":
			answer := strings.TrimSpace(m.input.Value())
			m.pending.reply <- answer
			m.pending = nil
			m.input.Blur()
			return m, waitPrompt(m.rt.promptCh)
		case "esc":
			m.pending.reply <- ""
			m.pending = nil
			m.input.Blur()
			return m, waitPrompt(m.rt.promptCh)
		}
		var cmd tea.Cmd
		m.input, cmd = m.input.Update(msg)
		return m, cmd
	}

	if m.filterOn {
		switch msg.String() {
		case "enter":
			m.filterOn = false
			m.viewport.SetContent(m.filteredLogs())
			m.viewport.GotoBottom()
			return m, nil
		case "esc":
			m.filterOn = false
			m.filter = ""
			m.input.Blur()
			m.viewport.SetContent(m.filteredLogs())
			return m, nil
		}
		var cmd tea.Cmd
		m.input, cmd = m.input.Update(msg)
		m.filter = m.input.Value()
		m.viewport.SetContent(m.filteredLogs())
		return m, cmd
	}

	switch msg.String() {
	case "q", "ctrl+c", "esc":
		m.rt.session.Stop(3 * time.Second)
		return m, tea.Quit
	case "enter", " ":
		if m.running {
			m.rt.session.Stop(3 * time.Second)
			m.running = false
			m.done = true
			m.errText = "已手动停止"
			return m, nil
		}
		m.errText = ""
		m.summary = ""
		m.done = false
		m.running = true
		go m.rt.start()
		return m, nil
	case "/":
		m.filterOn = true
		m.input.Reset()
		m.input.Focus()
		return m, textinput.Blink
	case "up", "k":
		m.viewport.LineUp(1)
	case "down", "j":
		m.viewport.LineDown(1)
	case "pgup":
		m.viewport.ViewUp()
	case "pgdown":
		m.viewport.ViewDown()
	case "g":
		m.viewport.GotoTop()
	case "G":
		m.viewport.GotoBottom()
	}
	return m, nil
}

func (m *model) resize() {
	if m.height <= 0 || m.width <= 0 {
		return
	}
	headerH := 1 + len(m.order) + 3
	footerH := 4
	h := m.height - headerH - footerH
	if h < 3 {
		h = 3
	}
	// 卡片自身还有 2 行边框和左右各 1 字符内边距，宽度要扣掉。
	m.viewport.Width = max(m.width-6, 20)
	m.viewport.Height = h
	m.viewport.SetContent(m.filteredLogs())
}

func (m *model) row(name string) *accountRow {
	if r, ok := m.accounts[name]; ok {
		return r
	}
	r := &accountRow{name: name, state: app.StateQueued}
	m.accounts[name] = r
	m.order = append(m.order, name)
	sort.Strings(m.order)
	return r
}

func (m *model) formatLog(e logx.Entry) string {
	ts := e.Time.Format("15:04:05")
	level := e.Level
	var style lipgloss.Style
	switch level {
	case "ERROR":
		style = styleErr
	case "WARNING":
		style = styleWarn
	case "SUCCESS":
		style = styleOK
	case "DEBUG":
		style = styleMuted
	default:
		style = lipgloss.NewStyle()
	}
	text := fmt.Sprintf("%s %s %s", styleMuted.Render(ts), style.Render(fmt.Sprintf("%-7s", level)), e.Message)
	if e.Account != "" && e.Account != "系统" {
		text = fmt.Sprintf("%s %s %s %s", styleMuted.Render(ts), styleAccent.Render(e.Account),
			style.Render(fmt.Sprintf("%-7s", level)), e.Message)
	}
	return text
}

func (m *model) filteredLogs() string {
	if m.filter == "" {
		return strings.Join(m.logs, "\n")
	}
	needle := strings.ToLower(m.filter)
	out := make([]string, 0, len(m.logs))
	for _, line := range m.logs {
		if strings.Contains(strings.ToLower(line), needle) {
			out = append(out, line)
		}
	}
	return strings.Join(out, "\n")
}

func (m *model) View() string {
	if m.width == 0 {
		return "正在启动…"
	}
	var b strings.Builder

	status := styleOK.Render("● 运行中")
	if !m.running {
		status = styleMuted.Render("○ 空闲")
		if m.errText != "" {
			status = styleErr.Render("● 失败")
		}
	}
	b.WriteString(styleTitle.Render(fmt.Sprintf(" WeBan %s  ", version.String())) + status)
	if m.summary != "" && m.errText == "" {
		b.WriteString("  " + styleMuted.Render(m.summary))
	}
	b.WriteString("\n")

	header := styleMuted.Render(fmt.Sprintf("  %-18s %-8s %-12s %s", "账号", "状态", "进度", "说明"))
	b.WriteString(header + "\n")
	if len(m.order) == 0 {
		b.WriteString(styleMuted.Render("  等待账号载入…") + "\n")
	}
	for _, name := range m.order {
		r := m.accounts[name]
		stateStyle := styleMuted
		switch r.state {
		case app.StateDone:
			stateStyle = styleOK
		case app.StateFailed:
			stateStyle = styleErr
		case app.StateStopped:
			stateStyle = styleWarn
		case app.StateStudy, app.StateExam, app.StateLogin:
			stateStyle = styleAccent
		}
		progress := "-"
		if r.need > 0 {
			progress = fmt.Sprintf("%d/%d", r.done, r.need)
		}
		b.WriteString(fmt.Sprintf("  %-18s %s %-12s %s\n",
			truncate(name, 18),
			stateStyle.Render(fmt.Sprintf("%-8s", r.state)),
			progress,
			styleMuted.Render(truncate(r.detail, 40))))
	}

	card := styleCard.Width(max(m.width-6, 20)).Render(m.viewport.View())
	b.WriteString(card + "\n")

	if m.pending != nil {
		b.WriteString(styleAccent.Render("? " + m.pending.message) + "\n")
		b.WriteString(m.input.View() + "\n")
		b.WriteString(styleMuted.Render("  Enter 提交 · Esc 跳过"))
		return b.String()
	}
	if m.filterOn {
		b.WriteString(styleAccent.Render("/ 过滤: ") + m.input.View() + "\n")
		return b.String()
	}
	help := " Enter 开始/停止 · q 退出 · / 过滤 · ↑↓ 滚动 · g/G 首尾"
	if !m.running {
		help = " Enter 重新开始 · q 退出 · ↑↓ 滚动"
	}
	if m.errText != "" {
		b.WriteString(styleErr.Render("  " + truncate(m.errText, max(m.width-4, 20))) + "\n")
	} else {
		b.WriteString(styleMuted.Render("  "+m.summary) + "\n")
	}
	b.WriteString(styleMuted.Render(help))
	return b.String()
}

func truncate(s string, n int) string {
	if n <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// Run 启动 TUI，返回进程退出码。
func Run(cli config.CLI) int {
	rt := newRuntime(cli)
	m := newModel(rt)
	p := tea.NewProgram(m, tea.WithAltScreen())
	rt.program = p
	go rt.start()
	if _, err := p.Run(); err != nil {
		fmt.Println("界面异常退出：", err)
		return 1
	}
	rt.session.Stop(3 * time.Second)
	logx.SetConsole(true)
	return 0
}
