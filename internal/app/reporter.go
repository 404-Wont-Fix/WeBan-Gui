package app

// 账号状态文案。GUI 与 TUI 共用同一套取值。
const (
	StateQueued  = "排队"
	StateLogin   = "登录中"
	StateStudy   = "学习中"
	StateExam    = "考试中"
	StateDone    = "完成"
	StateFailed  = "失败"
	StateStopped = "已停止"
)

// AccountStatus 是单个账号的状态快照。
type AccountStatus struct {
	Name   string
	State  string
	Detail string
}

// Progress 是项目级学习进度。
type Progress struct {
	Name    string
	Project string
	Done    int
	Need    int
}

// RunSummary 是一次运行结束后的汇总。
type RunSummary struct {
	Success int
	Failed  int
	Stopped int
}

// Reporter 接收运行过程中的结构化状态。
// 实现可能被多个账号 goroutine 同时调用，必须自行保证并发安全，且不能阻塞。
type Reporter interface {
	Account(AccountStatus)
	Project(Progress)
	Summary(RunSummary)
}

func markAccount(r Reporter, name, state, detail string) {
	if r == nil {
		return
	}
	r.Account(AccountStatus{Name: name, State: state, Detail: detail})
}

func reportProgress(r Reporter, name, project string, done, need int) {
	if r == nil {
		return
	}
	r.Project(Progress{Name: name, Project: project, Done: done, Need: need})
}

func reportSummary(r Reporter, s RunSummary) {
	if r == nil {
		return
	}
	r.Summary(s)
}
