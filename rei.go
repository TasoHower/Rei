// Package rei 是给宿主用的门面包：把「模型 + 工区 + 会话」装配成一次
// 可以立刻跑起来的默认组合。
//
// 它不引入任何新语义，只是把 agents / session / tools / provider 的默认装配
// 收成一处，让第一个可用程序从「8 个 import、110 行」降到 20 行：
//
//	r, err := rei.New(
//	    rei.WithOpenAI("https://api.deepseek.com/v1", os.Getenv("REI_API_KEY"), "deepseek-chat"),
//	    rei.WithWorkspace("."),
//	)
//	if err != nil {
//	    log.Fatal(err)
//	}
//	defer r.Close(context.Background())
//
//	r.Ask(ctx, "统计本仓库有多少个 Go 文件")
//	r.Run(ctx, rei.Print(os.Stdout))
//
// 需要换模型协议、压缩策略、存储或审批时，用 WithProvider / WithCompressor /
// WithStore / WithApproval 覆盖；门面包覆盖不到的部分，绕开它直接用
// session + agents 即可——门面包只是一层糖，不是新的抽象层。
package rei

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/tasohower/rei/agents"
	"github.com/tasohower/rei/compress"
	"github.com/tasohower/rei/core"
	"github.com/tasohower/rei/events"
	"github.com/tasohower/rei/logx"
	"github.com/tasohower/rei/session"
	"github.com/tasohower/rei/tools"
	"github.com/tasohower/rei/tools/builtin"
)

// 门面包的默认值。它们只影响「没有显式指定」时的装配结果。
const (
	// DefaultSessionID 是未指定会话 id 时使用的 id。
	DefaultSessionID = "default"
	// DefaultMaxIterations 是单次运行的 ReAct 轮次上限。
	DefaultMaxIterations = 16
	// DefaultContextWindow 是默认压缩器假定的模型窗口。
	DefaultContextWindow = 64_000
	// DefaultKeepRecent 是默认压缩器逐字保留的最近消息条数。
	DefaultKeepRecent = 8
)

// Runtime 是一个装配好的运行环境：一个长时会话 + 一个可复用的运行引擎。
//
// 生命周期：New 之后可以直接 Ask / Run 多次；结束时必须 Close，
// 否则在跑的运行不会被等待收尾。
type Runtime struct {
	loop *agents.AgentLoop
	sess *session.Session
}

// New 按选项装配运行时。未显式指定的部分取默认值：
// 内存存储、近窗压缩器、16 轮上限、人在环审批关闭。
func New(opts ...Option) (*Runtime, error) {
	cfg := config{
		sessionID:     DefaultSessionID,
		maxIterations: DefaultMaxIterations,
		store:         session.NewMemoryStore(),
	}
	for _, opt := range opts {
		opt(&cfg)
	}
	log := logx.OrDefault(cfg.logger)
	if cfg.err != nil {
		log.Error("[New] invalid runtime options", "err", logx.Clip(cfg.err.Error(), 300))
		return nil, cfg.err
	}
	if cfg.prov == nil {
		log.Error("[New] provider is required")
		return nil, errors.New("rei: 必须指定模型接入（WithOpenAI 或 WithProvider）")
	}
	if cfg.model == "" {
		log.Error("[New] model is required")
		return nil, errors.New("rei: 必须指定模型名")
	}

	engine := cfg.engine
	if engine == nil {
		engine = tools.NewEngine(tools.WithLogger(cfg.logger))
	}
	if cfg.workspace != "" {
		if err := builtin.RegisterWorkspace(engine, cfg.workspace); err != nil {
			log.Error("[New] workspace registration failed",
				"workspace", cfg.workspace, "err", logx.Clip(err.Error(), 300))
			return nil, err
		}
	}

	compressor := cfg.compressor
	if compressor == nil {
		compressor = compress.RecentWindow{
			Trigger:    compress.Trigger{ContextWindow: DefaultContextWindow},
			KeepRecent: DefaultKeepRecent,
		}
	}

	loopOpts := []agents.Option{
		agents.WithLogger(cfg.logger),
		agents.WithModel(cfg.model),
		agents.WithToolEngine(engine),
		agents.WithMaxIterations(cfg.maxIterations),
		agents.WithCompressor(compressor),
	}
	if cfg.maxCost > 0 {
		loopOpts = append(loopOpts, agents.WithMaxCost(cfg.maxCost))
	}
	if cfg.readOnly {
		loopOpts = append(loopOpts, agents.WithReadOnlyMode())
	}
	loop, err := agents.NewAgentLoop(cfg.prov, loopOpts...)
	if err != nil {
		log.Error("[New] agent loop initialization failed", "err", logx.Clip(err.Error(), 300))
		return nil, err
	}

	sessOpts := []session.Option{
		session.WithStore(cfg.store),
		session.WithLogger(cfg.logger),
	}
	if cfg.approval {
		sessOpts = append(sessOpts, session.WithHumanApproval())
	}
	sess, err := session.New(cfg.sessionID, loop, sessOpts...)
	if err != nil {
		log.Error("[New] session initialization failed",
			"session", cfg.sessionID, "err", logx.Clip(err.Error(), 300))
		return nil, err
	}
	log.Info("[New] runtime initialized",
		"session", cfg.sessionID, "model", cfg.model, "tools", len(engine.Names()),
		"workspace", cfg.workspace, "read_only", cfg.readOnly, "approval", cfg.approval)
	return &Runtime{loop: loop, sess: sess}, nil
}

// Session 返回底层会话，用于审批、历史、用量等门面包没有收进来的操作。
func (r *Runtime) Session() *session.Session { return r.sess }

// Loop 返回底层运行引擎；同一个引擎可以被多个会话共享。
func (r *Runtime) Loop() *agents.AgentLoop { return r.loop }

// ID 返回会话 id。
func (r *Runtime) ID() string { return r.sess.ID() }

// Ask 把一条用户文本消息放进输入队列后立即返回，不触发运行。
func (r *Runtime) Ask(ctx context.Context, text string) error {
	if r == nil || r.sess == nil {
		return errors.New("rei: Runtime 未初始化")
	}
	return r.sess.Ask(ctx, core.NewUserTextMessage(text))
}

// Run 消费输入队列并跑一轮；handler 可以为 nil（此时不产出任何事件）。
func (r *Runtime) Run(ctx context.Context, handler events.EventHandler) error {
	if r == nil || r.sess == nil {
		return errors.New("rei: Runtime 未初始化")
	}
	return r.sess.Run(ctx, handler)
}

// Close 优雅关闭会话：先取消在跑的运行，再等它收尾（最多等到 ctx 结束）。
// 重复调用是安全的。
func (r *Runtime) Close(ctx context.Context) error {
	if r == nil || r.sess == nil {
		return nil
	}
	return r.sess.Shutdown(ctx, nil)
}

// PrintText 返回一个只把正文增量写到 w 的处理器。
func PrintText(w io.Writer) events.EventHandler {
	return func(_ context.Context, e events.Event) {
		if chunk, ok := e.(*events.ContentChunk); ok {
			_, _ = io.WriteString(w, chunk.Text)
		}
	}
}

// Print 返回一个适合 CLI 演示的处理器：正文增量直接写 w，
// 工具调用与结束摘要另起一行。
func Print(w io.Writer) events.EventHandler {
	return func(_ context.Context, e events.Event) {
		switch ev := e.(type) {
		case *events.ContentChunk:
			_, _ = io.WriteString(w, ev.Text)
		case *events.ToolRunStart:
			_, _ = fmt.Fprintf(w, "\n[工具] %s %s\n", ev.Name, ev.Arguments)
		case *events.ToolRunEnd:
			status := "成功"
			if ev.IsError {
				status = "失败"
			}
			_, _ = fmt.Fprintf(w, "[工具结果] %s：%s（%dms）\n", status, firstLine(ev.Content), ev.DurationMS)
		case *events.AgentEnd:
			_, _ = fmt.Fprintf(w, "\n[结束] 原因=%s 输入=%d 输出=%d 成本=%dµUSD\n",
				ev.FinishReason, ev.Usage.Input, ev.Usage.Output, ev.Usage.Cost.Total())
		}
	}
}

// firstLine 截取首行，避免把整段工具输出打满屏幕。
func firstLine(s string) string {
	if idx := strings.IndexByte(s, '\n'); idx >= 0 {
		s = s[:idx]
	}
	if runes := []rune(s); len(runes) > 60 {
		return string(runes[:60]) + "…"
	}
	return s
}
