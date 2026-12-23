package config

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/BurntSushi/toml"
)

// FormAccount 是设置界面中的一个账号。userId 与 token 用于 Token 登录。
type FormAccount struct {
	TenantName string `json:"tenantName" toml:"tenant_name"`
	Username   string `json:"username" toml:"username"`
	Password   string `json:"password" toml:"password"`
	UserID     string `json:"userId" toml:"user_id,omitempty"`
	Token      string `json:"token" toml:"token,omitempty"`
}

func (a FormAccount) empty() bool {
	return strings.TrimSpace(a.TenantName) == "" &&
		strings.TrimSpace(a.Username) == "" &&
		strings.TrimSpace(a.Password) == "" &&
		strings.TrimSpace(a.UserID) == "" &&
		strings.TrimSpace(a.Token) == ""
}

// FormAI 是 [ai] 段的表单视图。
type FormAI struct {
	Enable     bool   `json:"enable"`
	BaseURL    string `json:"baseUrl"`
	APIKey     string `json:"apiKey"`
	Model      string `json:"model"`
	Timeout    int    `json:"timeout"`
	MaxRetries int    `json:"maxRetries"`
}

// Form 是设置界面与 TOML 之间的中间结构，字段名与前端 JSON 一致。
type Form struct {
	Accounts            []FormAccount `json:"accounts"`
	StudyMode           string        `json:"studyMode"`
	ExamMode            string        `json:"examMode"`
	RandomAnswer        bool          `json:"randomAnswer"`
	StudyTime           string        `json:"studyTime"`
	VideoSpeed          float64       `json:"videoSpeed"`
	ExamQuestionTime    string        `json:"examQuestionTime"`
	ExamSubmitMatchRate int           `json:"examSubmitMatchRate"`
	MaxWorkers          int           `json:"maxWorkers"`
	BrowserPath         string        `json:"browserPath"`
	CDPHost             string        `json:"cdpHost"`
	CDPPort             int           `json:"cdpPort"`
	Debug               bool          `json:"debug"`
	CaptchaURL          string        `json:"captchaUrl"`
	CaptchaToken        string        `json:"captchaToken"`
	JupiterFallback     bool          `json:"jupiterFallback"`
	AI                  FormAI        `json:"ai"`
}

// FormFromFile 把解析后的配置文件转成表单视图，缺省值与运行时兜底保持一致。
func FormFromFile(f File) Form {
	form := Form{
		StudyMode:           AsText(Get(nil, f.Settings, "study_mode", "true")),
		ExamMode:            AsText(Get(nil, f.Settings, "exam_mode", "true")),
		RandomAnswer:        AsBool(Get(nil, f.Settings, "random_answer", true)),
		StudyTime:           AsText(Get(nil, f.Settings, "study_time", "20,10")),
		VideoSpeed:          floatOr(Get(nil, f.Settings, "video_speed", 2), 2),
		ExamQuestionTime:    AsText(Get(nil, f.Settings, "exam_question_time", "3,3")),
		ExamSubmitMatchRate: intOr(Get(nil, f.Settings, "exam_submit_match_rate", 90), 90),
		MaxWorkers:          intOr(Get(nil, f.Settings, "max_workers", 5), 5),
		BrowserPath:         AsText(Get(nil, f.Settings, "browser_path", "")),
		CDPHost:             AsText(Get(nil, f.Settings, "cdp_host", "")),
		CDPPort:             intOr(Get(nil, f.Settings, "cdp_port", 0), 0),
		Debug:               AsBool(Get(nil, f.Settings, "debug", false)),
		CaptchaURL:          AsText(Get(nil, f.Settings, "captcha_url", "")),
		CaptchaToken:        AsText(Get(nil, f.Settings, "captcha_token", "")),
		JupiterFallback:     AsBool(Get(nil, f.Settings, "jupiter_fallback", false)),
		AI: FormAI{
			Enable:     AsBool(Get(nil, f.AI, "enable", false)),
			BaseURL:    AsText(Get(nil, f.AI, "base_url", "https://opencode.ai/zen/v1")),
			APIKey:     AsText(Get(nil, f.AI, "api_key", "")),
			Model:      AsText(Get(nil, f.AI, "model", "nemotron-3-ultra-free")),
			Timeout:    intOr(Get(nil, f.AI, "timeout", 60), 60),
			MaxRetries: intOr(Get(nil, f.AI, "max_retries", 2), 2),
		},
	}
	for _, acc := range f.Account {
		item := FormAccount{
			TenantName: AsText(acc["tenant_name"]),
			Username:   AsText(acc["username"]),
			Password:   AsText(acc["password"]),
			UserID:     AsText(acc["user_id"]),
			Token:      AsText(acc["token"]),
		}
		if item.empty() {
			continue
		}
		form.Accounts = append(form.Accounts, item)
	}
	if form.Accounts == nil {
		form.Accounts = []FormAccount{}
	}
	return form
}

func floatOr(v any, def float64) float64 {
	n, err := AsFloat(v)
	if err != nil {
		return def
	}
	return n
}

func intOr(v any, def int) int {
	n, err := AsInt(v)
	if err != nil {
		return def
	}
	return n
}

// Validate 校验表单中的枚举、数值和非空账号。
func (f Form) Validate() error {
	switch f.StudyMode {
	case "false", "true", "force":
	default:
		return fmt.Errorf("学习模式无效：%s", f.StudyMode)
	}
	switch f.ExamMode {
	case "false", "true", "perfect", "force":
	default:
		return fmt.Errorf("考试模式无效：%s", f.ExamMode)
	}
	if strings.TrimSpace(f.StudyTime) == "" {
		return errors.New("学习时长不能为空")
	}
	if strings.TrimSpace(f.ExamQuestionTime) == "" {
		return errors.New("考试答题时长不能为空")
	}
	if f.VideoSpeed < 0 {
		return errors.New("视频倍速不能小于 0")
	}
	if f.ExamSubmitMatchRate < 0 || f.ExamSubmitMatchRate > 100 {
		return errors.New("最低匹配率必须在 0~100 之间")
	}
	if f.MaxWorkers < 1 {
		return errors.New("最大并发数不能小于 1")
	}
	if f.CDPPort < 0 || f.CDPPort > 65535 {
		return errors.New("CDP 端口必须在 0~65535 之间")
	}
	if f.AI.Timeout < 0 {
		return errors.New("AI 超时时间不能小于 0")
	}
	if f.AI.MaxRetries < 0 {
		return errors.New("AI 重试次数不能小于 0")
	}
	for i, acc := range f.Accounts {
		if acc.empty() {
			continue
		}
		no := i + 1
		if strings.TrimSpace(acc.TenantName) == "" {
			return fmt.Errorf("第 %d 个账号缺少学校全称", no)
		}
		user := strings.TrimSpace(acc.Username)
		id := strings.TrimSpace(acc.UserID)
		token := strings.TrimSpace(acc.Token)
		if user == "" && (id == "" || token == "") {
			return fmt.Errorf("第 %d 个账号缺少用户名，或 user_id 与 token", no)
		}
	}
	return nil
}

// SaveForm 把表单写回 TOML：保留旧文件中的未知键，账号级额外字段按学校+用户名合并。
func SaveForm(path string, f Form) error {
	base := File{}
	existing, err := Load(path)
	if err == nil {
		base = existing
	} else if !os.IsNotExist(err) {
		return err
	}
	settings := base.Settings
	if settings == nil {
		settings = map[string]any{}
	}
	settings["study_mode"] = f.StudyMode
	settings["exam_mode"] = f.ExamMode
	settings["random_answer"] = f.RandomAnswer
	settings["study_time"] = f.StudyTime
	settings["video_speed"] = f.VideoSpeed
	settings["exam_question_time"] = f.ExamQuestionTime
	settings["exam_submit_match_rate"] = f.ExamSubmitMatchRate
	settings["max_workers"] = f.MaxWorkers
	settings["browser_path"] = f.BrowserPath
	settings["cdp_host"] = f.CDPHost
	settings["cdp_port"] = f.CDPPort
	settings["debug"] = f.Debug
	settings["captcha_url"] = f.CaptchaURL
	settings["captcha_token"] = f.CaptchaToken
	settings["jupiter_fallback"] = f.JupiterFallback

	ai := base.AI
	if ai == nil {
		ai = map[string]any{}
	}
	ai["enable"] = f.AI.Enable
	ai["base_url"] = f.AI.BaseURL
	ai["api_key"] = f.AI.APIKey
	ai["model"] = f.AI.Model
	ai["timeout"] = f.AI.Timeout
	ai["max_retries"] = f.AI.MaxRetries

	accounts := make([]map[string]any, 0, len(f.Accounts))
	used := make([]bool, len(base.Account))
	for _, acc := range f.Accounts {
		if acc.empty() {
			continue
		}
		item := matchAccount(base.Account, used, acc)
		if item == nil {
			item = map[string]any{}
		}
		item["tenant_name"] = acc.TenantName
		item["username"] = acc.Username
		item["password"] = acc.Password
		if strings.TrimSpace(acc.UserID) != "" {
			item["user_id"] = acc.UserID
		} else {
			delete(item, "user_id")
		}
		if strings.TrimSpace(acc.Token) != "" {
			item["token"] = acc.Token
		} else {
			delete(item, "token")
		}
		accounts = append(accounts, item)
	}

	out := struct {
		Settings map[string]any   `toml:"settings"`
		AI       map[string]any   `toml:"ai"`
		Account  []map[string]any `toml:"account"`
	}{
		Settings: settings,
		AI:       ai,
		Account:  accounts,
	}
	var buf bytes.Buffer
	buf.WriteString("# WeBan 配置文件（由设置界面生成）\n\n")
	if err := toml.NewEncoder(&buf).Encode(out); err != nil {
		return err
	}
	return writeAtomic(path, buf.Bytes())
}

func matchAccount(list []map[string]any, used []bool, acc FormAccount) map[string]any {
	for i, item := range list {
		if used[i] {
			continue
		}
		tenant := AsText(item["tenant_name"])
		user := AsText(item["username"])
		id := AsText(item["user_id"])
		if strings.TrimSpace(tenant) != strings.TrimSpace(acc.TenantName) {
			continue
		}
		if strings.TrimSpace(acc.Username) != "" && strings.TrimSpace(user) == strings.TrimSpace(acc.Username) {
			used[i] = true
			return item
		}
		if strings.TrimSpace(acc.Username) == "" && id != "" && id == strings.TrimSpace(acc.UserID) {
			used[i] = true
			return item
		}
	}
	return nil
}

func writeAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	tmp, err := os.CreateTemp(dir, ".weban-*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(name)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(name)
		return err
	}
	if err := os.Chmod(name, 0o644); err != nil {
		os.Remove(name)
		return err
	}
	if err := os.Rename(name, path); err != nil {
		os.Remove(name)
		return err
	}
	return nil
}
