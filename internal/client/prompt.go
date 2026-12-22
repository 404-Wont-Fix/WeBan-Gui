package client

import "context"

// Prompter 接管需要人工输入的场景：登录验证码、考试手动作答。
// CLI 下为 nil，走终端；GUI / TUI 提供自己的实现。
type Prompter interface {
	Ask(ctx context.Context, prompt string) (string, error)
}

// ImagePrompter 是可选能力：能把验证码图片一起交给界面显示。
type ImagePrompter interface {
	AskImage(ctx context.Context, prompt string, image []byte) (string, error)
}
