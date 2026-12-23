//go:build gui

package gui

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/hangone/WeBan/internal/app"
	"github.com/hangone/WeBan/internal/client"
	"github.com/hangone/WeBan/internal/config"
	"github.com/hangone/WeBan/internal/logx"
	"github.com/hangone/WeBan/internal/paths"
)

type accountView struct {
	Name   string `json:"name"`
	School string `json:"school"`
	State  string `json:"state"`
	Detail string `json:"detail"`
	Done   int    `json:"done"`
	Need   int    `json:"need"`
}

type logEvent struct {
	Time    string `json:"time"`
	Level   string `json:"level"`
	Account string `json:"account"`
	Message string `json:"message"`
}

type promptEvent struct {
	ID      string `json:"id"`
	Message string `json:"message"`
	Image   string `json:"image"`
}

type runEvent struct {
	Running  bool   `json:"running"`
	Stopping bool   `json:"stopping"`
	Summary  string `json:"summary"`
	Error    string `json:"error"`
}

type configEvent struct {
	Path string `json:"path"`
	Text string `json:"text"`
}

type toastEvent struct {
	Level   string `json:"level"`
	Message string `json:"message"`
}

type firstRunEvent struct {
	FirstRun bool `json:"firstRun"`
}

type settingsSavedEvent struct {
	OK      bool   `json:"ok"`
	Message string `json:"message"`
}

type tenantResultEvent struct {
	ID          string   `json:"id"`
	OK          bool     `json:"ok"`
	Code        string   `json:"code"`
	Message     string   `json:"message"`
	Suggestions []string `json:"suggestions"`
}

// Service 是绑定给前端的门面。
type Service struct {
	appMu sync.Mutex
	app   *application.App

	session *app.Session
	cli     config.CLI

	// firstRun 表示本次启动时还没释放 config.toml，用于自动弹出配置向导。
	firstRun atomic.Bool

	mu       sync.Mutex
	accounts map[string]*accountView
	order    []string
	summary  string

	promptSeq atomic.Int64
	pending   sync.Map // id(string) -> chan string

	// stopping 表示已经发出取消信号但运行还没收尾，期间不许再次开始。
	stopping atomic.Bool
}

func NewService(cli config.CLI, firstRun bool) *Service {
	s := &Service{
		session:  app.NewSession(),
		cli:      cli,
		accounts: map[string]*accountView{},
	}
	s.firstRun.Store(firstRun)
	return s
}

func (s *Service) attach(a *application.App) {
	s.appMu.Lock()
	s.app = a
	s.appMu.Unlock()
	s.registerEvents(a)
}

func (s *Service) emit(name string, payload any) {
	s.appMu.Lock()
	a := s.app
	s.appMu.Unlock()
	if a == nil {
		return
	}
	a.Event.Emit(name, payload)
}

// ---------- Reporter ----------

func (s *Service) Account(st app.AccountStatus) {
	s.mu.Lock()
	v := s.account(st.Name)
	// 学校名取不到就留空，前端只显示账号名。
	v.State = st.State
	v.Detail = st.Detail
	snapshot := s.snapshotLocked()
	s.mu.Unlock()
	s.emit("state:accounts", snapshot)
}

func (s *Service) Project(p app.Progress) {
	s.mu.Lock()
	v := s.account(p.Name)
	v.Done, v.Need = p.Done, p.Need
	snapshot := s.snapshotLocked()
	s.mu.Unlock()
	s.emit("state:accounts", snapshot)
}

func (s *Service) Summary(sum app.RunSummary) {
	s.mu.Lock()
	s.summary = fmt.Sprintf("成功 %d · 失败 %d · 已停止 %d", sum.Success, sum.Failed, sum.Stopped)
	snapshot := s.snapshotLocked()
	s.mu.Unlock()
	s.emit("state:accounts", snapshot)
	s.emitRun("")
}

func (s *Service) account(name string) *accountView {
	if v, ok := s.accounts[name]; ok {
		return v
	}
	v := &accountView{Name: name, State: app.StateQueued}
	s.accounts[name] = v
	s.order = append(s.order, name)
	sort.Strings(s.order)
	return v
}

func (s *Service) snapshotLocked() []accountView {
	out := make([]accountView, 0, len(s.order))
	for _, name := range s.order {
		out = append(out, *s.accounts[name])
	}
	return out
}

// ---------- Prompter ----------

func (s *Service) Ask(ctx context.Context, message string) (string, error) {
	return s.ask(ctx, message, "")
}

func (s *Service) AskImage(ctx context.Context, message string, image []byte) (string, error) {
	encoded := ""
	if len(image) > 0 {
		encoded = "data:image/png;base64," + base64.StdEncoding.EncodeToString(image)
	}
	return s.ask(ctx, message, encoded)
}

func (s *Service) ask(ctx context.Context, message, image string) (string, error) {
	id := fmt.Sprintf("p%d", s.promptSeq.Add(1))
	reply := make(chan string, 1)
	s.pending.Store(id, reply)
	defer s.pending.Delete(id)
	s.emit("state:prompt", promptEvent{ID: id, Message: message, Image: image})
	select {
	case v := <-reply:
		return v, nil
	case <-ctx.Done():
		s.emit("state:prompt", promptEvent{})
		return "", ctx.Err()
	}
}

// ---------- 事件注册 ----------

func (s *Service) registerEvents(a *application.App) {
	a.Event.On("ui:ready", func(e *application.CustomEvent) {
		s.preloadAccounts()
		s.emitConfig()
		s.emitSettings()
		s.emitRun("")
		s.emit("state:firstrun", firstRunEvent{FirstRun: s.firstRun.Load()})
	})
	a.Event.On("ui:start", func(e *application.CustomEvent) {
		s.start(asStrings(asMap(e.Data)["accounts"]))
	})
	a.Event.On("ui:stop", func(e *application.CustomEvent) {
		s.stop()
	})
	a.Event.On("ui:prompt-answer", func(e *application.CustomEvent) {
		data := asMap(e.Data)
		id := asString(data["id"])
		value := asString(data["value"])
		if ch, ok := s.pending.Load(id); ok {
			select {
			case ch.(chan string) <- value:
			default:
			}
		}
	})
	a.Event.On("ui:settings-save", func(e *application.CustomEvent) {
		data := asMap(e.Data)
		raw, ok := data["form"].(map[string]any)
		if !ok {
			s.emit("state:settings-saved", settingsSavedEvent{OK: false, Message: "设置数据无效"})
			s.emit("toast", toastEvent{Level: "error", Message: "设置数据无效"})
			return
		}
		if s.session.Running() {
			s.emit("state:settings-saved", settingsSavedEvent{OK: false, Message: "请先停止任务再修改配置"})
			s.emit("toast", toastEvent{Level: "warning", Message: "请先停止任务再修改配置"})
			return
		}
		b, err := json.Marshal(raw)
		if err != nil {
			s.emit("state:settings-saved", settingsSavedEvent{OK: false, Message: "设置数据无效"})
			s.emit("toast", toastEvent{Level: "error", Message: "设置数据无效"})
			return
		}
		var form config.Form
		if err := json.Unmarshal(b, &form); err != nil {
			s.emit("state:settings-saved", settingsSavedEvent{OK: false, Message: "设置数据无效"})
			s.emit("toast", toastEvent{Level: "error", Message: "设置数据无效"})
			return
		}
		if err := form.Validate(); err != nil {
			s.emit("state:settings-saved", settingsSavedEvent{OK: false, Message: err.Error()})
			s.emit("toast", toastEvent{Level: "error", Message: err.Error()})
			return
		}
		if err := config.SaveForm(paths.ConfigPath, form); err != nil {
			s.emit("state:settings-saved", settingsSavedEvent{OK: false, Message: "保存失败：" + err.Error()})
			s.emit("toast", toastEvent{Level: "error", Message: "保存失败：" + err.Error()})
			return
		}
		s.firstRun.Store(false)
		s.emitSettings()
		s.emitConfig()
		s.preloadAccounts()
		s.emit("state:settings-saved", settingsSavedEvent{OK: true, Message: "配置已保存"})
		s.emit("toast", toastEvent{Level: "success", Message: "配置已保存"})
	})
	a.Event.On("ui:tenant-verify", func(e *application.CustomEvent) {
		data := asMap(e.Data)
		id := asString(data["id"])
		name := asString(data["tenantName"])
		go s.verifyTenant(id, name)
	})
	a.Event.On("ui:config-save", func(e *application.CustomEvent) {
		text := asString(asMap(e.Data)["text"])
		if err := config.ValidTOML(text); err != nil {
			s.emit("toast", toastEvent{Level: "error", Message: "TOML 格式错误：" + err.Error()})
			return
		}
		if err := os.WriteFile(paths.ConfigPath, []byte(text), 0o644); err != nil {
			s.emit("toast", toastEvent{Level: "error", Message: "保存失败：" + err.Error()})
			return
		}
		s.firstRun.Store(false)
		s.emit("toast", toastEvent{Level: "success", Message: "配置已保存"})
		s.emitConfig()
		s.emitSettings()
		s.preloadAccounts()
	})
	a.Event.On("ui:open-logs", func(e *application.CustomEvent) {
		// 默认不创建日志目录；用户主动打开时再创建，避免空目录。
		if paths.LogsDir != "" {
			_ = os.MkdirAll(paths.LogsDir, 0o755)
		}
		openPath(paths.LogsDir)
	})
}

func (s *Service) emitAccounts() {
	s.mu.Lock()
	snapshot := s.snapshotLocked()
	s.mu.Unlock()
	s.emit("state:accounts", snapshot)
}

// preloadAccounts 按配置文件重建账号列表（状态为排队）。
// 每次重建都会移除已删除的账号，同时保留仍在配置里的账号运行状态。
func (s *Service) preloadAccounts() {
	file, err := config.Load(paths.ConfigPath)
	s.mu.Lock()
	existing := s.accounts
	s.accounts = map[string]*accountView{}
	s.order = nil
	if err != nil {
		s.mu.Unlock()
		s.emitAccounts()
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
		if _, ok := s.accounts[name]; ok {
			continue
		}
		view := &accountView{Name: name, State: app.StateQueued}
		if old, ok := existing[name]; ok {
			view.State = old.State
			view.Detail = old.Detail
			view.Done = old.Done
			view.Need = old.Need
		}
		if school := config.AsText(acc["tenant_name"]); school != "" {
			view.School = school
		}
		if view.State == "" {
			view.State = app.StateQueued
		}
		s.accounts[name] = view
		s.order = append(s.order, name)
	}
	snapshot := s.snapshotLocked()
	s.mu.Unlock()
	s.emit("state:accounts", snapshot)
}

func (s *Service) emitConfig() {
	text, err := os.ReadFile(paths.ConfigPath)
	if err != nil {
		text = []byte{}
	}
	s.emit("data:config", configEvent{Path: paths.ConfigPath, Text: string(text)})
}

func (s *Service) emitSettings() {
	file, err := config.Load(paths.ConfigPath)
	if err != nil {
		file = config.File{}
	}
	s.emit("data:settings", config.FormFromFile(file))
}

// verifyTenant 在后台查询学校列表，确认学校全称对应的代码是否存在。
func (s *Service) verifyTenant(id, name string) {
	res := tenantResultEvent{ID: id}
	if strings.TrimSpace(name) == "" {
		res.Message = "请先填写学校全称"
		s.emit("state:tenant-verified", res)
		return
	}
	lookup, err := client.LookupTenant(name, s.cli.Debug)
	if err != nil {
		res.Message = "验证失败：" + err.Error()
		s.emit("state:tenant-verified", res)
		return
	}
	if lookup.Code != "" {
		res.OK = true
		res.Code = lookup.Code
		res.Message = "学校验证通过，代码 " + lookup.Code
		s.emit("state:tenant-verified", res)
		return
	}
	res.Suggestions = lookup.Suggestions
	if len(lookup.Suggestions) > 0 {
		res.Message = "未找到完全匹配的学校，你可能想找：" + strings.Join(lookup.Suggestions, "、")
	} else {
		res.Message = "未找到该学校，请检查学校全称是否与登录页完全一致"
	}
	s.emit("state:tenant-verified", res)
}

func (s *Service) emitRun(errText string) {
	s.mu.Lock()
	summary := s.summary
	s.mu.Unlock()
	s.emit("state:run", runEvent{
		Running:  s.session.Running(),
		Stopping: s.stopping.Load(),
		Summary:  summary,
		Error:    errText,
	})
}

// ---------- 运行控制 ----------

// debugEnabled 读取命令行与配置文件中的 debug 开关。
func (s *Service) debugEnabled() bool {
	if s.cli.Debug {
		return true
	}
	file, err := config.Load(paths.ConfigPath)
	if err != nil {
		return false
	}
	return config.AsBool(config.Get(nil, file.Settings, "debug", false))
}

func (s *Service) start(selected []string) {
	if s.session.Running() || s.stopping.Load() {
		return
	}
	if len(selected) == 0 {
		s.emit("toast", toastEvent{Level: "warning", Message: "请先在左侧勾选要运行的账号"})
		return
	}
	// 保留完整账号列表，只重置运行状态；未勾选账号不会被执行。
	s.mu.Lock()
	for _, view := range s.accounts {
		view.State = app.StateQueued
		view.Detail = ""
		view.Done = 0
		view.Need = 0
	}
	s.summary = ""
	s.mu.Unlock()
	s.emitAccounts()

	debug := s.debugEnabled()
	logx.SetConsole(debug)
	setConsoleVisible(debug)
	remove := logx.AddHook(func(e logx.Entry) {
		s.emit("state:log", logEvent{
			Time:    e.Time.Format("15:04:05"),
			Level:   e.Level,
			Account: e.Account,
			Message: e.Message,
		})
	})
	opts := app.RunOptions{
		CLI:              s.cli,
		AllowPrompts:     true,
		Prompter:         s,
		Reporter:         s,
		FileLogs:         &debug,
		SelectedAccounts: selected,
	}
	if err := s.session.Start(opts); err != nil {
		remove()
		s.stopping.Store(false)
		s.emitRun(err.Error())
		return
	}
	s.emitRun("")
	go func() {
		defer remove()
		for s.session.Running() {
			time.Sleep(150 * time.Millisecond)
		}
		errText := ""
		if err := s.session.Err(); err != nil && !errors.Is(err, context.Canceled) {
			errText = err.Error()
		}
		s.stopping.Store(false)
		s.emitAccounts()
		s.emitRun(errText)
	}()
}

func (s *Service) stop() {
	if !s.session.Running() {
		return
	}
	if !s.stopping.CompareAndSwap(false, true) {
		return
	}
	s.emit("toast", toastEvent{Level: "info", Message: "正在停止，等待当前步骤结束…"})
	// 先把「停止中」推给界面：按钮立刻锁定，不再出现点了没反应的错觉。
	s.emitRun("")
	s.session.Cancel()
	go func() {
		deadline := time.Now().Add(20 * time.Second)
		for s.session.Running() && time.Now().Before(deadline) {
			time.Sleep(100 * time.Millisecond)
		}
		if s.session.Running() {
			s.emit("toast", toastEvent{Level: "warning", Message: "网络请求尚未返回，稍后会自动停止"})
			return
		}
		s.emitAccounts()
		s.emitRun("")
	}()
}

// ---------- 辅助 ----------

func asMap(v any) map[string]any {
	if m, ok := v.(map[string]any); ok {
		return m
	}
	return map[string]any{}
}

func asString(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	if v == nil {
		return ""
	}
	return fmt.Sprint(v)
}

func asStrings(v any) []string {
	switch list := v.(type) {
	case []string:
		return list
	case []any:
		out := make([]string, 0, len(list))
		for _, item := range list {
			if s := asString(item); s != "" {
				out = append(out, s)
			}
		}
		return out
	default:
		return nil
	}
}

func openPath(path string) {
	if path == "" {
		return
	}
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("explorer", path)
	case "darwin":
		cmd = exec.Command("open", path)
	default:
		cmd = exec.Command("xdg-open", path)
	}
	_ = cmd.Start()
}
