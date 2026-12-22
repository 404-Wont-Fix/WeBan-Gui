package logx

import (
	"sync"
	"time"
)

// Entry 是一条日志记录。GUI / TUI 通过 Hook 订阅。
type Entry struct {
	Time    time.Time
	Level   string
	Account string
	Message string
}

// Hook 接收每一条日志。实现必须快速返回：只做投递，不要阻塞，也不要再写日志。
type Hook func(Entry)

type hookItem struct {
	id int
	fn Hook
}

var (
	hooksMu  sync.RWMutex
	hooks    []hookItem
	hookSeq  int
	console  = true
)

// AddHook 注册日志订阅，返回取消函数。
func AddHook(h Hook) func() {
	if h == nil {
		return func() {}
	}
	hooksMu.Lock()
	hookSeq++
	id := hookSeq
	hooks = append(hooks, hookItem{id: id, fn: h})
	hooksMu.Unlock()
	return func() {
		hooksMu.Lock()
		defer hooksMu.Unlock()
		next := make([]hookItem, 0, len(hooks))
		for _, cur := range hooks {
			if cur.id == id {
				continue
			}
			next = append(next, cur)
		}
		hooks = next
	}
}

// SetConsole 控制是否把日志写到终端。GUI / TUI 接管画面时应关闭。
func SetConsole(enabled bool) {
	hooksMu.Lock()
	console = enabled
	hooksMu.Unlock()
}

func emitHooks(entry Entry) {
	hooksMu.RLock()
	list := make([]hookItem, len(hooks))
	copy(list, hooks)
	hooksMu.RUnlock()
	for _, item := range list {
		item.fn(entry)
	}
}

func consoleEnabled() bool {
	hooksMu.RLock()
	defer hooksMu.RUnlock()
	return console
}
