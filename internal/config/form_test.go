package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFormFromFileDefaults(t *testing.T) {
	form := FormFromFile(File{})
	if form.ExamMode != "true" {
		t.Fatalf("exam_mode 默认值 = %q, want true", form.ExamMode)
	}
	if form.StudyMode != "true" || !form.RandomAnswer {
		t.Fatalf("默认学习配置不符合预期: %+v", form)
	}
	if form.MaxWorkers != 5 || form.ExamSubmitMatchRate != 90 {
		t.Fatalf("默认数值不符合预期: %+v", form)
	}
	if form.Accounts == nil {
		t.Fatal("Accounts 应为空切片而不是 nil")
	}
}

func TestSaveFormRoundTripPreservesUnknownKeys(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	base := `# 旧配置
[settings]
study_mode = "true"
custom_key = "keep"

[[account]]
tenant_name = "A大学"
username = "u1"
password = "p1"
extra = "keep-me"
`
	if err := os.WriteFile(path, []byte(base), 0o644); err != nil {
		t.Fatal(err)
	}
	form := FormFromFile(mustLoad(t, path))
	form.StudyMode = "force"
	form.ExamMode = "true"
	form.Accounts = []FormAccount{{TenantName: "A大学", Username: "u1", Password: "p2"}}
	if err := form.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if err := SaveForm(path, form); err != nil {
		t.Fatalf("SaveForm: %v", err)
	}

	reloaded := mustLoad(t, path)
	if got := AsText(reloaded.Settings["study_mode"]); got != "force" {
		t.Fatalf("study_mode = %q, want force", got)
	}
	if got := AsText(reloaded.Settings["custom_key"]); got != "keep" {
		t.Fatalf("自定义键丢失: %q", got)
	}
	if got := AsText(reloaded.Settings["exam_mode"]); got != "true" {
		t.Fatalf("exam_mode = %q, want true", got)
	}
	if len(reloaded.Account) != 1 {
		t.Fatalf("账号数量 = %d, want 1", len(reloaded.Account))
	}
	acc := reloaded.Account[0]
	if got := AsText(acc["password"]); got != "p2" {
		t.Fatalf("password = %q, want p2", got)
	}
	if got := AsText(acc["extra"]); got != "keep-me" {
		t.Fatalf("账号级未知键丢失: %q", got)
	}
}

func TestFormValidate(t *testing.T) {
	form := FormFromFile(File{})
	if err := form.Validate(); err != nil {
		t.Fatalf("默认表单应通过校验: %v", err)
	}
	bad := form
	bad.ExamMode = "bogus"
	if err := bad.Validate(); err == nil || !strings.Contains(err.Error(), "考试模式") {
		t.Fatalf("非法考试模式未被拒绝: %v", err)
	}
	bad = form
	bad.MaxWorkers = 0
	if err := bad.Validate(); err == nil {
		t.Fatal("并发数为 0 应被拒绝")
	}
	bad = form
	bad.Accounts = []FormAccount{{TenantName: "A大学"}}
	if err := bad.Validate(); err == nil || !strings.Contains(err.Error(), "用户名") {
		t.Fatalf("缺少用户名未被拒绝: %v", err)
	}
}

func mustLoad(t *testing.T, path string) File {
	t.Helper()
	f, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	return f
}
