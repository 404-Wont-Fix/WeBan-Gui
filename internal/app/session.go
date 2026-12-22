package app

import (
	"context"
	"errors"
	"sync"
	"time"
)

// ErrAlreadyRunning 表示上一次运行还没结束。
var ErrAlreadyRunning = errors.New("已有运行中的任务")

// Session 把一次运行包成可启动、可停止的对象，供 GUI / TUI 使用。
// 纯文本 CLI 直接调用 Run，不经过 Session。
type Session struct {
	mu      sync.Mutex
	running bool
	cancel  context.CancelFunc
	done    chan struct{}
	err     error
}

func NewSession() *Session {
	return &Session{}
}

// Start 在后台启动一次运行。running 期间重复调用返回 ErrAlreadyRunning。
func (s *Session) Start(opts RunOptions) error {
	s.mu.Lock()
	if s.running {
		s.mu.Unlock()
		return ErrAlreadyRunning
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	s.running = true
	s.cancel = cancel
	s.done = done
	s.err = nil
	s.mu.Unlock()

	go func() {
		defer func() {
			cancel()
			s.mu.Lock()
			s.running = false
			s.cancel = nil
			s.mu.Unlock()
			close(done)
		}()
		err := Run(ctx, opts)
		s.mu.Lock()
		s.err = err
		s.mu.Unlock()
	}()
	return nil
}

// Stop 请求停止并等待退出，超时则放弃等待。
func (s *Session) Stop(timeout time.Duration) bool {
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	done := s.cancelRun()
	if done == nil {
		return true
	}
	select {
	case <-done:
		return true
	case <-time.After(timeout):
		return false
	}
}

// Cancel 只发出取消信号，不等待运行结束，供界面立即反馈「停止中」。
func (s *Session) Cancel() {
	s.cancelRun()
}

func (s *Session) cancelRun() <-chan struct{} {
	s.mu.Lock()
	cancel := s.cancel
	done := s.done
	s.mu.Unlock()
	if cancel == nil || done == nil {
		return nil
	}
	cancel()
	return done
}

func (s *Session) Running() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.running
}

func (s *Session) Err() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.err
}
