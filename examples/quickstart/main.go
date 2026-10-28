// quickstart 用 20 行演示如何把 Rei 嵌进一个命令行宿主：
// 一个会话、一套工区工具、流式打印正文与工具调用。
//
// 用法：
//
//	export REI_API_KEY=sk-...
//	export REI_BASE_URL=https://api.deepseek.com/v1   # 可选
//	export REI_MODEL=deepseek-chat                    # 可选
//	go run ./examples/quickstart "统计本仓库有多少个 Go 文件"
//
// 需要自定义事件渲染、审批交互或存储后端时，看 README 的「手动装配」一节，
// 那里用的是 session + agents 的完整 API。
package main

import (
	"context"
	"os"
	"strings"

	"github.com/tasohower/rei"
)

func main() {
	prompt := strings.Join(os.Args[1:], " ")
	if strings.TrimSpace(prompt) == "" {
		prompt = "用一句话说明这个仓库是什么，并列出顶层目录。"
	}

	baseURL := os.Getenv("REI_BASE_URL")
	if baseURL == "" {
		baseURL = "https://api.deepseek.com/v1"
	}
	model := os.Getenv("REI_MODEL")
	if model == "" {
		model = "deepseek-chat"
	}

	r, err := rei.New(
		rei.WithOpenAI(baseURL, os.Getenv("REI_API_KEY"), model),
		rei.WithWorkspace("."),
		rei.WithSessionID("quickstart"),
	)
	if err != nil {
		panic(err)
	}
	defer func() { _ = r.Close(context.Background()) }()

	if err := r.Ask(context.Background(), prompt); err != nil {
		panic(err)
	}
	if err := r.Run(context.Background(), rei.Print(os.Stdout)); err != nil {
		panic(err)
	}
}
