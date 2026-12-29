package rei

import (
	"github.com/tasohower/rei/compress"
	"github.com/tasohower/rei/logx"
	"github.com/tasohower/rei/provider"
	"github.com/tasohower/rei/session"
	"github.com/tasohower/rei/tools"
)

// Option 配置门面包的装配结果。
//
// 选项按顺序应用；任何一个选项报错，New 会直接返回该错误，
// 不会再尝试装配（避免「一半配置生效」的隐式状态）。
type Option func(*config)

// config 是 New 的装配中间态。
type config struct {
	prov          provider.Provider
	model         string
	workspace     string
	engine        *tools.Engine
	store         session.Store
	sessionID     string
	maxIterations int
	maxCost       int64
	readOnly      bool
	approval      bool
	compressor    compress.Compressor
	logger        logx.Logger
	// err 是选项阶段收集到的第一个错误。
	err error
}

// fail 记录第一个错误，后续选项短路。
func (c *config) fail(err error) {
	if c.err == nil && err != nil {
		c.err = err
	}
}

// WithOpenAI 使用 OpenAI 兼容的 /chat/completions 端点。
//
// baseURL 例如 https://api.deepseek.com/v1；apiKey 为空时不发 Authorization
// 头（适合本地网关）。需要 Anthropic / Responses 协议时改用 WithProvider。
func WithOpenAI(baseURL, apiKey, model string) Option {
	return func(c *config) {
		if c.err != nil {
			return
		}
		p, err := provider.NewOpenAI(provider.OpenAIConfig{BaseURL: baseURL, APIKey: apiKey})
		if err != nil {
			c.fail(err)
			return
		}
		c.prov = p
		c.model = model
	}
}

// WithProvider 使用任意 provider.Provider 实现；model 是传给模型的名字。
func WithProvider(p provider.Provider, model string) Option {
	return func(c *config) {
		c.prov = p
		c.model = model
	}
}

// WithWorkspace 把默认工区工具集（read_file / write_file / edit_file /
// glob / grep / bash / http_get / run_python / ask_user）注册到引擎上，
// 并把路径限制在 root 内。不指定时引擎里没有内置工具。
func WithWorkspace(root string) Option {
	return func(c *config) { c.workspace = root }
}

// WithEngine 使用外部构造好的工具引擎（可与 WithWorkspace 叠加注册）。
func WithEngine(engine *tools.Engine) Option {
	return func(c *config) { c.engine = engine }
}

// WithStore 设置持久化实现；不指定时使用进程内存储（进程退出即丢）。
func WithStore(store session.Store) Option {
	return func(c *config) { c.store = store }
}

// WithSessionID 设置会话 id；同一个 id 配合同一个 Store 即可跨进程恢复历史。
func WithSessionID(id string) Option {
	return func(c *config) { c.sessionID = id }
}

// WithMaxIterations 设置单次运行的 ReAct 轮次上限。
func WithMaxIterations(n int) Option {
	return func(c *config) {
		if n > 0 {
			c.maxIterations = n
		}
	}
}

// WithMaxCost 设置单次运行的预算上限（µUSD）；<=0 表示不限制。
func WithMaxCost(microUSD int64) Option {
	return func(c *config) { c.maxCost = microUSD }
}

// WithReadOnly 由内核拒绝非只读工具，适合「只让它看、不让它改」的场景。
func WithReadOnly() Option {
	return func(c *config) { c.readOnly = true }
}

// WithApproval 打开人在环：工具调用进入审批队列，由宿主决定放行。
// 默认关闭——没有显式开启时工具直接放行。
func WithApproval() Option {
	return func(c *config) { c.approval = true }
}

// WithCompressor 替换压缩策略；不指定时使用近窗压缩器（不调用模型）。
func WithCompressor(compressor compress.Compressor) Option {
	return func(c *config) { c.compressor = compressor }
}

// WithLogger 注入结构化日志；未注入时默认丢弃。*slog.Logger 满足 logx.Logger。
func WithLogger(l logx.Logger) Option {
	return func(c *config) { c.logger = l }
}
