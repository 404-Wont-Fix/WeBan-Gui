// 交互约定（所有界面共用一套语义，避免歧义）：
//
//	enter   确认 / 主界面开始或停止任务
//	s       打开设置页（仅在未运行时）
//	esc     返回上一级；在主界面就是退出应用（有任务时先请求停止）
//	ctrl+c  强制退出，任何输入状态下都立即生效，不等待收尾
//	/       在主界面打开日志过滤
//	↑↓ j k  滚动日志；PgUp/PgDn 翻页；g/G 跳到首尾
//
// 字母键（包括 q）在输入框里一律作为普通字符输入，不做退出快捷键。
package tui

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/hangone/WeBan/internal/app"
	"github.com/hangone/WeBan/internal/config"
	"github.com/hangone/WeBan/internal/logx"
	"github.com/hangone/WeBan/internal/paths"
	"github.com/hangone/WeBan/internal/version"
)

const (
	maxLogLines = 2000
	headerH     = 3
	gapW        = 1
	sideMinW    = 30
	sideMaxW    = 42
)

var (
	colAccent = lipgloss.AdaptiveColor{Light: "#2F5AF3", Dark: "#7AA2F7"}
	colOK     = lipgloss.AdaptiveColor{Light: "#1F8A4C", Dark: "#9ECE6A"}
	colWarn   = lipgloss.AdaptiveColor{Light: "#B25E00", Dark: "#E0AF68"}
	colErr    = lipgloss.AdaptiveColor{Light: "#C81E3C", Dark: "#F7768E"}
	colMuted  = lipgloss.AdaptiveColor{Light: "#8A8F98", Dark: "#565F89"}
	colText   = lipgloss.AdaptiveColor{Light: "#22252B", Dark: "#C0CAF5"}
	colBorder = lipgloss.AdaptiveColor{Light: "#D3D6DC", Dark: "#2F3549"}

	stBorder = lipgloss.NewStyle().Foreground(colBorder)
	stAccent = lipgloss.NewStyle().Foreground(colAccent)
	stOK     = lipgloss.NewStyle().Foreground(colOK)
	stWarn   = lipgloss.NewStyle().Foreground(colWarn)
	stErr    = lipgloss.NewStyle().Foreground(colErr)
	stMuted  = lipgloss.NewStyle().Foreground(colMuted)
	stText   = lipgloss.NewStyle().Foreground(colText)
	stBrand  = lipgloss.NewStyle().Bold(true).Foreground(colAccent)
	stTitle  = lipgloss.NewStyle().Foreground(colMuted).Bold(true)
	stKey    = lipgloss.NewStyle().Foreground(colAccent).Bold(true)
	stLabel  = lipgloss.NewStyle().Foreground(colText).Bold(true)
)

// 消息类型
type (
	accountMsg  app.AccountStatus
	progressMsg app.Progress
	summaryMsg  app.RunSummary
	logMsg      logx.Entry
	runDoneMsg  struct{ err error }
	promptMsg   struct {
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
func (r *Runtime) Account(s app.AccountStatus) { r.send(accountMsg(s)) }
func (r *Runtime) Project(p app.Progress)      { r.send(progressMsg(p)) }
func (r *Runtime) Summary(s app.RunSummary)    { r.send(summaryMsg(s)) }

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
		r.send(runDoneMsg{err: err})
		return
	}
	go func() {
		for r.session.Running() {
			time.Sleep(150 * time.Millisecond)
		}
		remove()
		r.send(runDoneMsg{err: r.session.Err()})
	}()
}

type accountRow struct {
	name   string
	state  string
	detail string
	done   int
	need   int
}

type logLine struct {
	time    string
	level   string
	account string
	message string
}

type settingKind int

const (
	settingText settingKind = iota
	settingChoice
	settingBool
)

// settingField 是 TUI 设置页的一项，值统一用字符串表示，保存时再校验。
type settingField struct {
	label   string
	kind    settingKind
	choices []string
	secret  bool
	get     func(*config.Form) string
	set     func(*config.Form, string) error
}

func settingFields() []settingField {
	text := func(fn func(*config.Form, string)) func(*config.Form, string) error {
		return func(f *config.Form, v string) error { fn(f, v); return nil }
	}
	setInt := func(fn func(*config.Form, int)) func(*config.Form, string) error {
		return func(f *config.Form, v string) error {
			n, err := strconv.Atoi(strings.TrimSpace(v))
			if err != nil {
				return fmt.Errorf("请输入整数")
			}
			fn(f, n)
			return nil
		}
	}
	setFloat := func(fn func(*config.Form, float64)) func(*config.Form, string) error {
		return func(f *config.Form, v string) error {
			n, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
			if err != nil {
				return fmt.Errorf("请输入数字")
			}
			fn(f, n)
			return nil
		}
	}
	speed := func(f *config.Form) string {
		if f.VideoSpeed == float64(int(f.VideoSpeed)) {
			return strconv.Itoa(int(f.VideoSpeed))
		}
		return strconv.FormatFloat(f.VideoSpeed, 'f', -1, 64)
	}
	return []settingField{
		{label: "学习模式", kind: settingChoice, choices: []string{"false", "true", "force"},
			get: func(f *config.Form) string { return f.StudyMode }, set: text(func(f *config.Form, v string) { f.StudyMode = v })},
		{label: "考试模式", kind: settingChoice, choices: []string{"false", "true", "perfect", "force"},
			get: func(f *config.Form) string { return f.ExamMode }, set: text(func(f *config.Form, v string) { f.ExamMode = v })},
		{label: "题库外随机作答", kind: settingBool,
			get: func(f *config.Form) string { return boolText(f.RandomAnswer) }, set: text(func(f *config.Form, v string) { f.RandomAnswer = config.Truthy(v) })},
		{label: "学习时长（基础,上限）", get: func(f *config.Form) string { return f.StudyTime }, set: text(func(f *config.Form, v string) { f.StudyTime = v })},
		{label: "视频倍速", kind: settingChoice, choices: []string{"0", "1", "2"},
			get: speed, set: setFloat(func(f *config.Form, v float64) { f.VideoSpeed = v })},
		{label: "考试答题时长（基础,上限）", get: func(f *config.Form) string { return f.ExamQuestionTime }, set: text(func(f *config.Form, v string) { f.ExamQuestionTime = v })},
		{label: "最低交卷匹配率（%）", get: func(f *config.Form) string { return strconv.Itoa(f.ExamSubmitMatchRate) }, set: setInt(func(f *config.Form, v int) { f.ExamSubmitMatchRate = v })},
		{label: "最大并发数", get: func(f *config.Form) string { return strconv.Itoa(f.MaxWorkers) }, set: setInt(func(f *config.Form, v int) { f.MaxWorkers = v })},
		{label: "浏览器路径", get: func(f *config.Form) string { return f.BrowserPath }, set: text(func(f *config.Form, v string) { f.BrowserPath = v })},
		{label: "CDP 主机", get: func(f *config.Form) string { return f.CDPHost }, set: text(func(f *config.Form, v string) { f.CDPHost = v })},
		{label: "CDP 端口", get: func(f *config.Form) string { return strconv.Itoa(f.CDPPort) }, set: setInt(func(f *config.Form, v int) { f.CDPPort = v })},
		{label: "验证码服务地址", get: func(f *config.Form) string { return f.CaptchaURL }, set: text(func(f *config.Form, v string) { f.CaptchaURL = v })},
		{label: "验证码服务令牌", secret: true, get: func(f *config.Form) string { return f.CaptchaToken }, set: text(func(f *config.Form, v string) { f.CaptchaToken = v })},
		{label: "jupiter 补发轨迹", kind: settingBool,
			get: func(f *config.Form) string { return boolText(f.JupiterFallback) }, set: text(func(f *config.Form, v string) { f.JupiterFallback = config.Truthy(v) })},
		{label: "调试模式", kind: settingBool,
			get: func(f *config.Form) string { return boolText(f.Debug) }, set: text(func(f *config.Form, v string) { f.Debug = config.Truthy(v) })},
		{label: "AI 搜题", kind: settingBool,
			get: func(f *config.Form) string { return boolText(f.AI.Enable) }, set: text(func(f *config.Form, v string) { f.AI.Enable = config.Truthy(v) })},
		{label: "AI 接口地址", get: func(f *config.Form) string { return f.AI.BaseURL }, set: text(func(f *config.Form, v string) { f.AI.BaseURL = v })},
		{label: "AI API Key", secret: true, get: func(f *config.Form) string { return f.AI.APIKey }, set: text(func(f *config.Form, v string) { f.AI.APIKey = v })},
		{label: "AI 模型", get: func(f *config.Form) string { return f.AI.Model }, set: text(func(f *config.Form, v string) { f.AI.Model = v })},
		{label: "AI 超时（秒）", get: func(f *config.Form) string { return strconv.Itoa(f.AI.Timeout) }, set: setInt(func(f *config.Form, v int) { f.AI.Timeout = v })},
		{label: "AI 重试次数", get: func(f *config.Form) string { return strconv.Itoa(f.AI.MaxRetries) }, set: setInt(func(f *config.Form, v int) { f.AI.MaxRetries = v })},
	}
}

func boolText(v bool) string {
	if v {
		return "true"
	}
	return "false"
}

type settingsState struct {
	form    config.Form
	cursor  int
	editing bool
	status  string
}

type model struct {
	rt       *Runtime
	width    int
	height   int
	accounts map[string]*accountRow
	order    []string
	logs     []logLine
	offset   int
	input    textinput.Model
	pending  *promptRequest
	filter   string
	filterOn bool
	summary  string
	running  bool
	stopping bool
	done     bool
	errText  string
	spin     spinner.Model
	// settingsOn 表示当前显示设置页。
	settingsOn bool
	settings   settingsState
	// forceQuit 表示用户按了 ctrl+c，退出时不再等待任务收尾。
	forceQuit bool
}

func newModel(rt *Runtime) *model {
	ti := textinput.New()
	ti.Placeholder = "输入答案后回车"
	ti.CharLimit = 512
	ti.Prompt = "› "
	sp := spinner.New()
	sp.Spinner = spinner.MiniDot
	sp.Style = stOK
	return &model{
		rt:       rt,
		input:    ti,
		accounts: map[string]*accountRow{},
		spin:     sp,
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
	return tea.Batch(waitPrompt(m.rt.promptCh), m.spin.Tick)
}

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.resize()
		return m, nil

	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spin, cmd = m.spin.Update(msg)
		return m, cmd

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
		m.logs = append(m.logs, logLine{
			time:    e.Time.Format("15:04:05"),
			level:   e.Level,
			account: e.Account,
			message: e.Message,
		})
		if len(m.logs) > maxLogLines {
			m.logs = m.logs[len(m.logs)-maxLogLines:]
		}
		return m, nil

	case runDoneMsg:
		m.running = false
		m.stopping = false
		m.done = true
		err := msg.err
		if err != nil {
			if strings.Contains(err.Error(), "context canceled") {
				m.errText = ""
			} else {
				m.errText = err.Error()
			}
		} else {
			m.errText = ""
		}
		return m, nil

	case promptMsg:
		req := msg.req
		m.pending = &req
		m.input.Reset()
		m.input.Focus()
		return m, textinput.Blink

	case tea.KeyMsg:
		// ctrl+c 是强制退出：任何输入状态下都立即生效。
		if msg.String() == "ctrl+c" {
			m.forceQuit = true
			m.rt.session.Cancel()
			return m, tea.Quit
		}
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
			m.input.Placeholder = "输入答案后回车"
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
			m.input.Blur()
			m.input.Placeholder = "输入答案后回车"
			m.offset = 0
			return m, nil
		case "esc":
			m.filterOn = false
			m.filter = ""
			m.input.Blur()
			m.input.Placeholder = "输入答案后回车"
			m.offset = 0
			return m, nil
		}
		var cmd tea.Cmd
		m.input, cmd = m.input.Update(msg)
		m.filter = strings.TrimSpace(m.input.Value())
		m.offset = 0
		return m, cmd
	}

	if m.settingsOn {
		return m.handleSettingsKey(msg)
	}

	_, logH := m.logViewport()
	switch msg.String() {
	case "enter":
		if m.running {
			if !m.stopping {
				m.stopping = true
				m.rt.session.Cancel()
			}
			return m, nil
		}
		m.errText = ""
		m.summary = ""
		m.done = false
		m.running = true
		m.stopping = false
		m.offset = 0
		m.logs = nil
		go m.rt.start()
		return m, nil
	case "s", "S":
		// 运行中不允许改配置，避免与当前任务不一致。
		if !m.running {
			m.openSettings()
		}
		return m, nil
	case "/":
		m.filterOn = true
		m.input.Reset()
		m.input.Placeholder = "输入关键字过滤日志"
		m.input.Focus()
		return m, textinput.Blink
	case "up", "k":
		m.scrollBy(1)
	case "down", "j":
		m.scrollBy(-1)
	case "pgup":
		m.scrollBy(logH)
	case "pgdown":
		m.scrollBy(-logH)
	case "g":
		m.scrollToTop()
	case "G":
		m.offset = 0
	case "esc":
		// 主界面按 esc = 退出应用；任务在跑时先请求停止，让流程体面收尾。
		if m.running {
			m.stopping = true
			m.rt.session.Cancel()
		}
		return m, tea.Quit
	}
	return m, nil
}

func (m *model) openSettings() {
	file, err := config.Load(paths.ConfigPath)
	if err != nil {
		file = config.File{}
	}
	m.settings = settingsState{form: config.FormFromFile(file)}
	m.settingsOn = true
	m.input.Blur()
	m.input.Reset()
	m.input.EchoMode = textinput.EchoNormal
	m.input.Placeholder = "输入后回车确认"
}

func (m *model) closeSettings() {
	m.settingsOn = false
	m.settings.editing = false
	m.settings.status = ""
	m.input.Blur()
	m.input.Reset()
	m.input.EchoMode = textinput.EchoNormal
	m.input.Placeholder = "输入答案后回车"
}

func (m *model) handleSettingsKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	fields := settingFields()
	if m.settings.editing {
		switch msg.String() {
		case "esc":
			m.settings.editing = false
			m.input.Blur()
			m.input.EchoMode = textinput.EchoNormal
			return m, nil
		case "enter":
			if m.settings.cursor < len(fields) {
				if err := fields[m.settings.cursor].set(&m.settings.form, m.input.Value()); err != nil {
					m.settings.status = "无效输入：" + err.Error()
					return m, nil
				}
			}
			m.settings.editing = false
			m.input.Blur()
			m.input.EchoMode = textinput.EchoNormal
			m.settings.status = ""
			return m, nil
		}
		var cmd tea.Cmd
		m.input, cmd = m.input.Update(msg)
		return m, cmd
	}
	switch msg.String() {
	case "esc":
		m.closeSettings()
	case "ctrl+s":
		m.saveSettings()
	case "up", "k":
		if m.settings.cursor > 0 {
			m.settings.cursor--
		}
	case "down", "j":
		if m.settings.cursor < len(fields)-1 {
			m.settings.cursor++
		}
	case "pgup":
		next := m.settings.cursor - 5
		if next < 0 {
			next = 0
		}
		m.settings.cursor = next
	case "pgdown":
		next := m.settings.cursor + 5
		if next > len(fields)-1 {
			next = len(fields) - 1
		}
		m.settings.cursor = next
	case "enter", " ":
		if m.settings.cursor >= len(fields) {
			return m, nil
		}
		f := fields[m.settings.cursor]
		if f.kind == settingText {
			m.settings.editing = true
			m.settings.status = ""
			m.input.Reset()
			m.input.SetValue(f.get(&m.settings.form))
			m.input.CursorEnd()
			m.input.EchoMode = textinput.EchoNormal
			if f.secret {
				m.input.EchoMode = textinput.EchoPassword
			}
			m.input.Placeholder = "输入后回车确认"
			m.input.Focus()
			return m, textinput.Blink
		}
		m.cycleSetting(f, 1)
	case "left", "h":
		if m.settings.cursor < len(fields) {
			m.cycleSetting(fields[m.settings.cursor], -1)
		}
	case "right", "l":
		if m.settings.cursor < len(fields) {
			m.cycleSetting(fields[m.settings.cursor], 1)
		}
	}
	return m, nil
}

func (m *model) cycleSetting(f settingField, dir int) {
	choices := f.choices
	if f.kind == settingBool {
		choices = []string{"false", "true"}
	}
	if f.kind == settingText || len(choices) == 0 {
		return
	}
	current := f.get(&m.settings.form)
	index := 0
	for i, choice := range choices {
		if choice == current {
			index = i
			break
		}
	}
	index = (index + dir + len(choices)) % len(choices)
	_ = f.set(&m.settings.form, choices[index])
	m.settings.status = ""
}

func (m *model) saveSettings() {
	if err := m.settings.form.Validate(); err != nil {
		m.settings.status = "校验失败：" + err.Error()
		return
	}
	if err := config.SaveForm(paths.ConfigPath, m.settings.form); err != nil {
		m.settings.status = "保存失败：" + err.Error()
		return
	}
	m.settings.status = "已保存，重新开始后生效"
	m.reloadAccounts()
}

func (m *model) reloadAccounts() {
	m.accounts = map[string]*accountRow{}
	m.order = nil
	m.preloadAccounts()
}

func (m *model) scrollBy(delta int) {
	m.offset += delta
	m.clampScroll()
}

func (m *model) scrollToTop() {
	_, logH := m.logViewport()
	m.offset = len(m.filteredLogs()) - logH
	m.clampScroll()
}

func (m *model) clampScroll() {
	_, logH := m.logViewport()
	maxOffset := len(m.filteredLogs()) - logH
	if maxOffset < 0 {
		maxOffset = 0
	}
	if m.offset > maxOffset {
		m.offset = maxOffset
	}
	if m.offset < 0 {
		m.offset = 0
	}
}

func (m *model) resize() {
	if m.height <= 0 || m.width <= 0 {
		return
	}
	m.input.Width = max(m.width-8, 12)
	m.clampScroll()
}

// logViewport 返回日志面板的外框尺寸（含边框）。
func (m *model) logViewport() (width, height int) {
	if m.width == 0 || m.height == 0 {
		return 0, 0
	}
	footer := m.footerHeight()
	body := m.height - headerH - footer
	if body < 5 {
		body = 5
	}
	if m.width >= 88 {
		side := m.sideWidth()
		return m.width - side - gapW, body
	}
	return m.width, body - m.sideHeight()
}

func (m *model) footerHeight() int {
	if m.settingsOn {
		return 1
	}
	if m.pending != nil {
		return 5
	}
	if m.filterOn {
		return 2
	}
	return 1
}

func (m *model) sideWidth() int {
	w := m.width / 3
	if w < sideMinW {
		w = sideMinW
	}
	if w > sideMaxW {
		w = sideMaxW
	}
	if w > m.width/2 {
		w = m.width / 2
	}
	return w
}

func (m *model) sideHeight() int {
	n := len(m.order)
	h := 3 + n
	if h < 3 {
		h = 3
	}
	if h > 7 {
		h = 7
	}
	body := m.height - headerH - m.footerHeight()
	if h > body-5 {
		h = body - 5
	}
	if h < 3 {
		h = 3
	}
	return h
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

// preloadAccounts 在还没开始运行时先把配置文件里的账号列出来，
// 让用户在按 enter 之前就能看到这次要跑哪些账号。
func (m *model) preloadAccounts() {
	if paths.ConfigPath == "" {
		return
	}
	file, err := config.Load(paths.ConfigPath)
	if err != nil {
		return
	}
	for _, acc := range file.Account {
		name := config.AsText(acc["username"])
		if name == "" {
			name = config.AsText(acc["user_id"])
		}
		if name == "" {
			continue
		}
		row := m.row(name)
		row.state = app.StateQueued
		if row.detail == "" {
			row.detail = "等待开始"
		}
	}
}

func (m *model) filteredLogs() []logLine {
	if m.filter == "" {
		return m.logs
	}
	needle := strings.ToLower(m.filter)
	out := make([]logLine, 0, len(m.logs))
	for _, line := range m.logs {
		if strings.Contains(strings.ToLower(line.account+" "+line.message), needle) {
			out = append(out, line)
		}
	}
	return out
}

func (m *model) View() string {
	if m.width == 0 || m.height == 0 {
		return "正在启动…"
	}
	body := m.renderBody()
	lines := make([]string, 0, m.height)
	lines = append(lines, m.renderHeader()...)
	lines = append(lines, body...)
	lines = append(lines, m.renderFooter()...)
	if len(lines) > m.height {
		lines = lines[:m.height]
	}
	for i, line := range lines {
		lines[i] = clip(line, m.width)
	}
	for len(lines) < m.height {
		lines = append(lines, "")
	}
	return strings.Join(lines, "\n")
}

func (m *model) renderHeader() []string {
	right := m.statusText()
	if m.summary != "" {
		right += "   " + stMuted.Render(m.summary)
	}
	if m.done && m.errText != "" {
		right = stErr.Render("● 失败")
	}
	inner := m.width - 4
	if inner < 10 {
		return panelLines("", []string{clip(stBrand.Render("WeBan"), max(m.width-2, 1))}, m.width, headerH, stTitle)
	}
	left := stBrand.Render("◆ WeBan") + " " + stMuted.Render(version.String())
	avail := inner - lipgloss.Width(left) - 1
	if lipgloss.Width(right) > avail {
		right = clip(right, avail)
	}
	gap := inner - lipgloss.Width(left) - lipgloss.Width(right)
	if gap < 1 {
		gap = 1
	}
	line := left + strings.Repeat(" ", gap) + right
	return panelLines("", []string{line}, m.width, headerH, stTitle)
}

func (m *model) statusText() string {
	if m.settingsOn {
		return stAccent.Render("◆") + " " + stAccent.Render("设置")
	}
	switch {
	case m.running && m.stopping:
		return stWarn.Render("●") + " " + stWarn.Render("停止中")
	case m.running:
		return m.spin.View() + " " + stOK.Render("运行中")
	case m.errText != "":
		return stErr.Render("●") + " " + stErr.Render("失败")
	default:
		return stMuted.Render("○") + " " + stMuted.Render("空闲")
	}
}

func (m *model) renderBody() []string {
	footer := m.footerHeight()
	bodyH := m.height - headerH - footer
	if bodyH < 5 {
		bodyH = 5
	}
	if m.settingsOn {
		return m.renderSettings(m.width, bodyH)
	}
	if m.width >= 88 {
		side := m.sideWidth()
		left := m.renderAccounts(side, bodyH)
		right := m.renderLogs(m.width-side-gapW, bodyH)
		return joinColumns(left, right, gapW, bodyH)
	}
	side := m.renderAccountsCompact(m.width, m.sideHeight())
	logs := m.renderLogs(m.width, bodyH-m.sideHeight())
	out := make([]string, 0, bodyH)
	out = append(out, side...)
	out = append(out, logs...)
	return out
}

func (m *model) renderSettings(w, h int) []string {
	fields := settingFields()
	inner := w - 4
	contentH := h - 2
	if contentH < 3 {
		contentH = 3
	}
	statusLines := 0
	if m.settings.status != "" {
		statusLines = 1
	}
	listH := contentH - 1 - statusLines
	if listH < 1 {
		listH = 1
	}
	if m.settings.cursor >= len(fields) {
		m.settings.cursor = len(fields) - 1
	}
	start := 0
	if m.settings.cursor >= listH {
		start = m.settings.cursor - listH + 1
	}
	note := fmt.Sprintf("账号 %d 个（账号编辑请用 GUI 或 config.toml）", len(m.settings.form.Accounts))
	lines := []string{stMuted.Render(clip(note, inner))}
	for i := start; i < len(fields) && i < start+listH; i++ {
		f := fields[i]
		value := f.get(&m.settings.form)
		if m.settings.editing && i == m.settings.cursor {
			value = m.input.View()
		}
		marker := "  "
		labelStyle := stText
		if i == m.settings.cursor {
			marker = stAccent.Render("› ")
			labelStyle = stAccent
		}
		label := padRight(clip(f.label, 28), 28)
		line := marker + labelStyle.Render(label) + " " + stText.Render(clip(value, max(inner-36, 8)))
		if f.kind != settingText {
			hint := strings.Join(f.choices, "/")
			if f.kind == settingBool {
				hint = "true/false"
			}
			line += "  " + stMuted.Render("["+hint+"]")
		}
		lines = append(lines, clip(line, inner))
	}
	if m.settings.status != "" {
		lines = append(lines, stWarn.Render(clip(m.settings.status, inner)))
	}
	return panelLines("设置", lines, w, h, stLabel)
}

func (m *model) renderAccounts(w, h int) []string {
	titleStyle := stLabel
	title := fmt.Sprintf("账号 · %d", len(m.order))
	lines := make([]string, 0, h)
	inner := w - 4
	rowLines := make([]string, 0, len(m.order)*2+1)
	if len(m.order) == 0 {
		rowLines = append(rowLines, stMuted.Render("未读取到账号"))
		rowLines = append(rowLines, stMuted.Render("请检查 config.toml"))
	}
	for _, name := range m.order {
		rowLines = append(rowLines, m.accountLines(m.accounts[name], inner)...)
	}
	// 内容超长时保留底部最新的状态。
	maxLines := h - 2
	if maxLines < 1 {
		maxLines = 1
	}
	if len(rowLines) > maxLines {
		hidden := len(rowLines) - maxLines + 1
		kept := append([]string{stMuted.Render(fmt.Sprintf("… 上方还有 %d 行", hidden))}, rowLines[len(rowLines)-maxLines+1:]...)
		rowLines = kept
	}
	lines = append(lines, rowLines...)
	return panelLines(title, lines, w, h, titleStyle)
}

func (m *model) renderAccountsCompact(w, h int) []string {
	inner := w - 4
	lines := make([]string, 0, h)
	if len(m.order) == 0 {
		lines = append(lines, stMuted.Render("未读取到账号，请检查 config.toml"))
	}
	for i, name := range m.order {
		if i >= h-2 {
			lines = append(lines, stMuted.Render(fmt.Sprintf("… 还有 %d 个账号", len(m.order)-i)))
			break
		}
		r := m.accounts[name]
		state := m.stateStyle(r.state).Render(r.state)
		progress := ""
		if r.need > 0 {
			progress = stMuted.Render(fmt.Sprintf("%d/%d", r.done, r.need))
		}
		line := stateDot(r.state) + " " + stText.Render(clip(r.name, max(inner-16, 8)))
		rest := state + "  " + progress
		gap := inner - lipgloss.Width(stateDot(r.state)) - 1 - lipgloss.Width(clip(r.name, max(inner-16, 8))) - lipgloss.Width(rest)
		if gap > 0 {
			line += strings.Repeat(" ", gap)
		} else {
			line += " "
		}
		line += rest
		lines = append(lines, line)
	}
	return panelLines("账号 · "+fmt.Sprint(len(m.order)), lines, w, h, stLabel)
}

func (m *model) accountLines(r *accountRow, inner int) []string {
	state := r.state
	if state == "" {
		state = app.StateQueued
	}
	stateText := m.stateStyle(state).Render(state)
	dot := stateDot(state)
	name := stText.Render(clip(r.name, max(inner-lipgloss.Width(stateText)-4, 6)))
	nameW := lipgloss.Width(name)
	stateW := lipgloss.Width(stateText)
	gap := inner - 2 - nameW - stateW
	if gap < 0 {
		gap = 0
	}
	head := dot + " " + name + strings.Repeat(" ", gap) + stateText

	progress := ""
	if r.need > 0 {
		progress = fmt.Sprintf("%d/%d", r.done, r.need)
	}
	second := "  "
	if r.need > 0 {
		second += m.progressBar(r.done, r.need, 8) + " " + stMuted.Render(progress)
		textW := inner - 2 - 8 - 1 - lipgloss.Width(progress) - 2
		if r.detail != "" && textW > 2 {
			second += "  " + stMuted.Render(clip(r.detail, textW))
		}
	} else {
		detail := r.detail
		if detail == "" {
			detail = "等待开始"
		}
		second += stMuted.Render(clip(detail, max(inner-2, 4)))
	}
	return []string{head, second}
}

func (m *model) progressBar(done, need, w int) string {
	if need <= 0 {
		return stMuted.Render(strings.Repeat("▱", w))
	}
	filled := done * w / need
	if filled > w {
		filled = w
	}
	if filled < 0 {
		filled = 0
	}
	return stAccent.Render(strings.Repeat("▰", filled)) + stMuted.Render(strings.Repeat("▱", w-filled))
}

func (m *model) stateStyle(state string) lipgloss.Style {
	switch state {
	case app.StateDone:
		return stOK
	case app.StateFailed:
		return stErr
	case app.StateStopped:
		return stWarn
	case app.StateStudy, app.StateExam, app.StateLogin:
		return stAccent
	default:
		return stMuted
	}
}

func stateDot(state string) string {
	switch state {
	case app.StateDone:
		return stOK.Render("●")
	case app.StateFailed:
		return stErr.Render("●")
	case app.StateStopped:
		return stWarn.Render("●")
	case app.StateStudy, app.StateExam, app.StateLogin:
		return stAccent.Render("●")
	default:
		return stMuted.Render("○")
	}
}

func (m *model) renderLogs(w, h int) []string {
	logs := m.filteredLogs()
	inner := w - 4
	contentH := h - 2
	if contentH < 1 {
		contentH = 1
	}
	m.clampScroll()
	end := len(logs) - m.offset
	if end < 0 {
		end = 0
	}
	start := end - contentH
	if start < 0 {
		start = 0
	}
	lines := make([]string, 0, contentH)
	for _, entry := range logs[start:end] {
		lines = append(lines, m.renderLogLine(entry, inner))
	}
	if len(lines) == 0 {
		if len(m.logs) == 0 {
			lines = append(lines, stMuted.Render("等待运行… 按 enter 开始"))
		} else {
			lines = append(lines, stMuted.Render("没有匹配的日志"))
		}
	}
	title := fmt.Sprintf("实时日志 · %d", len(logs))
	if m.offset > 0 {
		title += fmt.Sprintf(" · 已上翻 %d 行", m.offset)
	}
	return panelLines(title, lines, w, h, stLabel)
}

func (m *model) renderLogLine(entry logLine, inner int) string {
	ts := stMuted.Render(entry.time)
	glyph, style := logStyle(entry.level)
	glyph = style.Render(glyph)
	accW := 0
	acc := ""
	if entry.account != "" && entry.account != "系统" {
		accW = 12
		acc = stAccent.Render(padRight(clip(entry.account, accW), accW))
	}
	used := lipgloss.Width(ts) + 2 + lipgloss.Width(glyph) + 1
	if accW > 0 {
		used += accW + 2
	}
	msgW := inner - used
	if msgW < 4 {
		msgW = 4
	}
	parts := []string{ts, " ", glyph, " "}
	if accW > 0 {
		parts = append(parts, acc, "  ")
	}
	parts = append(parts, style.Render(clip(entry.message, msgW)))
	return strings.Join(parts, "")
}

func logStyle(level string) (string, lipgloss.Style) {
	switch level {
	case "ERROR":
		return "✗", stErr
	case "WARNING":
		return "!", stWarn
	case "SUCCESS":
		return "✓", stOK
	case "DEBUG":
		return "·", stMuted
	default:
		return "·", stText
	}
}

func (m *model) renderFooter() []string {
	if m.pending != nil {
		inner := m.width - 4
		msg := stWarn.Render("需要输入")
		lines := panelLines(msg, []string{
			stText.Render(clip(m.pending.message, max(inner, 8))),
			m.input.View(),
		}, m.width, 4, stWarn)
		lines = append(lines, stMuted.Render("  ")+stKey.Render("enter")+stMuted.Render(" 提交   ")+stKey.Render("esc")+stMuted.Render(" 跳过并返回   ")+stKey.Render("ctrl+c")+stMuted.Render(" 强制退出"))
		return lines
	}
	if m.filterOn {
		return []string{
			" " + stAccent.Render("/") + " " + m.input.View(),
			" " + stMuted.Render("enter 应用过滤 · esc 取消并返回 · ctrl+c 强制退出"),
		}
	}
	if m.settingsOn {
		if m.settings.editing {
			return []string{"  " + stKey.Render("enter") + stMuted.Render(" 保存当前项   ") + stKey.Render("esc") + stMuted.Render(" 取消编辑   ") + stKey.Render("ctrl+c") + stMuted.Render(" 强制退出")}
		}
		return []string{"  " + keyHint("↑↓", "选择") + stMuted.Render("   ") + keyHint("enter", "编辑/切换") + stMuted.Render("   ") + keyHint("ctrl+s", "保存") + stMuted.Render("   ") + keyHint("esc", "返回") + stMuted.Render("   ") + keyHint("ctrl+c", "强制退出")}
	}
	if m.stopping {
		return []string{"  " + stWarn.Render("正在停止…") + stMuted.Render("  等待当前步骤结束后自动收尾，") + stKey.Render("ctrl+c") + stMuted.Render(" 直接退出")}
	}
	var hints []string
	if m.running {
		hints = []string{keyHint("enter", "停止"), keyHint("esc", "退出"), keyHint("/", "过滤"), keyHint("↑↓", "滚动")}
	} else if m.done {
		hints = []string{keyHint("enter", "重新开始"), keyHint("s", "设置"), keyHint("esc", "退出"), keyHint("/", "过滤"), keyHint("↑↓", "滚动"), keyHint("g/G", "首尾")}
	} else {
		hints = []string{keyHint("enter", "开始"), keyHint("s", "设置"), keyHint("esc", "退出"), keyHint("/", "过滤"), keyHint("↑↓", "滚动")}
	}
	line := "  " + strings.Join(hints, stMuted.Render("   "))
	if m.done && m.errText != "" {
		return []string{clip(stErr.Render("  "+m.errText), m.width)}
	}
	return []string{line}
}

func keyHint(key, label string) string {
	return stKey.Render(key) + " " + stMuted.Render(label)
}

// panelLines 画一个圆角面板：标题写在左上角，内容按宽度裁剪、按高度补齐。
func panelLines(title string, content []string, w, h int, titleStyle lipgloss.Style) []string {
	if w < 4 || h < 2 {
		return nil
	}
	inner := w - 4
	top := "╭"
	if title != "" {
		top += "─ " + titleStyle.Render(title) + " "
	} else {
		top += "─"
	}
	right := w - 1 - lipgloss.Width(top)
	if right < 0 {
		top = clip(top, w-1)
		right = 0
	}
	top += strings.Repeat("─", right) + "╮"

	out := make([]string, 0, h)
	out = append(out, stBorder.Render(top))
	for i := 0; i < h-2; i++ {
		line := ""
		if i < len(content) {
			line = content[i]
		}
		out = append(out, stBorder.Render("│")+" "+padRight(clip(line, inner), inner)+" "+stBorder.Render("│"))
	}
	bottom := "╰" + strings.Repeat("─", w-2) + "╯"
	out = append(out, stBorder.Render(bottom))
	return out
}

func joinColumns(left, right []string, gap, height int) []string {
	wLeft := 0
	if len(left) > 0 {
		wLeft = lipgloss.Width(left[0])
	}
	out := make([]string, 0, height)
	for i := 0; i < height; i++ {
		l := ""
		if i < len(left) {
			l = left[i]
		}
		r := ""
		if i < len(right) {
			r = right[i]
		}
		out = append(out, padRight(l, wLeft)+strings.Repeat(" ", gap)+r)
	}
	return out
}

// clip 按显示宽度截断字符串，ANSI 转义序列与宽字符都由 ansi 处理。
func clip(s string, w int) string {
	if w <= 0 {
		return ""
	}
	if ansi.StringWidth(s) <= w {
		return s
	}
	return ansi.Truncate(s, w, "…")
}

func padRight(s string, w int) string {
	pad := w - lipgloss.Width(s)
	if pad <= 0 {
		return s
	}
	return s + strings.Repeat(" ", pad)
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// Run 启动 TUI，返回进程退出码。
func Run(cli config.CLI) int {
	if err := app.Prepare(cli); err != nil {
		fmt.Println("初始化数据目录失败：", err)
		return 1
	}
	// 首启释放配置文件，用户在按 enter 之前就能编辑。
	if _, err := app.EnsureData(); err != nil {
		fmt.Println("初始化配置文件失败：", err)
		return 1
	}
	rt := newRuntime(cli)
	m := newModel(rt)
	m.preloadAccounts()
	p := tea.NewProgram(m, tea.WithAltScreen())
	rt.program = p
	// 不自动开始：等用户在界面上按 enter 再启动任务。
	if _, err := p.Run(); err != nil {
		fmt.Println("界面异常退出：", err)
		return 1
	}
	if m.forceQuit {
		// ctrl+c：不再等待，进程退出即可。
		rt.session.Cancel()
	} else {
		rt.session.Stop(2 * time.Second)
	}
	logx.SetConsole(true)
	return 0
}
