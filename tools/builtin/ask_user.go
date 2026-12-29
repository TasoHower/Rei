package builtin

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/tasohower/rei/core"
	"github.com/tasohower/rei/events"
	"github.com/tasohower/rei/logx"
	"github.com/tasohower/rei/tools"
)

// askUserTool 让模型发起结构化提问（1~8 个问题，可带选项）。
//
// 它依赖运行注入的 events.Asker：没有配置提问器时直接返回错误，
// 而不是假装问过（那会让模型继续基于假设工作）。
type askUserTool struct{}

func (t *askUserTool) Name() string { return "ask_user" }

func (t *askUserTool) Description() string {
	return "Ask the human 1-8 structured questions and wait for the answers. Use it when a decision cannot be inferred from the repository."
}

func (t *askUserTool) CanParallel() bool { return false }

func (t *askUserTool) Parameters() json.RawMessage {
	return json.RawMessage(`{"type":"object","properties":{"questions":{"type":"array","minItems":1,"maxItems":8,"items":{"type":"object","properties":{"header":{"type":"string","description":"Short label (max 12 chars)."},"question":{"type":"string"},"options":{"type":"array","items":{"type":"object","properties":{"label":{"type":"string"},"description":{"type":"string"}},"required":["label"]}},"multi_select":{"type":"boolean"}},"required":["question"]}}},"required":["questions"]}`)
}

func (t *askUserTool) Call(ctx context.Context, call core.ToolCall) tools.Result {
	log := logx.FromContext(ctx)
	var args struct {
		Questions []events.Question `json:"questions"`
	}
	if err := decode(call, &args); err != nil {
		log.Warn("[askUserTool.Call] invalid arguments", "err", err)
		return tools.ErrorResult("%v", err)
	}
	if len(args.Questions) == 0 {
		log.Warn("[askUserTool.Call] no questions provided")
		return tools.ErrorResult("at least one question is required")
	}
	if len(args.Questions) > 8 {
		log.Warn("[askUserTool.Call] too many questions", "questions", len(args.Questions))
		return tools.ErrorResult("at most 8 questions are allowed")
	}

	info, _ := events.RunInfoFrom(ctx)
	if info.Asker == nil {
		log.Warn("[askUserTool.Call] no asker configured", "questions", len(args.Questions))
		return tools.ErrorResult("no asker is configured for this run; decide from the repository or ask in the final answer instead")
	}

	log.Debug("[askUserTool.Call] asking user questions", "questions", len(args.Questions))
	events.Emit(ctx, info.Emit, &events.AskUserQuestion{
		Base:      events.Base{RunID: info.RunID, ParentRunID: info.ParentRunID, Depth: info.Depth, Time: time.Now()},
		CallID:    call.ID,
		Questions: args.Questions,
	})

	answers, err := info.Asker.Ask(ctx, args.Questions)
	if err != nil {
		log.Warn("[askUserTool.Call] ask failed", "questions", len(args.Questions), "err", logx.Clip(err.Error(), 200))
		return tools.ErrorResult("ask failed: %v", err)
	}
	if len(answers) == 0 {
		log.Warn("[askUserTool.Call] user dismissed questions", "questions", len(args.Questions))
		return tools.ErrorResult("the human dismissed the questions; do not assume an answer")
	}
	log.Info("[askUserTool.Call] user answered questions",
		"questions", len(args.Questions), "answers", len(answers))

	var b strings.Builder
	for i, ans := range answers {
		q := ""
		if i < len(args.Questions) {
			q = args.Questions[i].Question
		}
		fmt.Fprintf(&b, "%d. %s\n   -> %s\n", i+1, q, ans)
	}
	return tools.Result{Content: strings.TrimRight(b.String(), "\n")}
}
