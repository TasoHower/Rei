// Package logx 定义 Rei 的结构化日志契约与默认实现。
package logx

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Level 是日志级别标签。
type Level string

const (
	LevelDebug Level = "DEBUG"
	LevelInfo  Level = "INFO"
	LevelWarn  Level = "WARN"
	LevelError Level = "ERROR"
)

// Attr 是一条结构化日志字段。
type Attr struct {
	Key   string
	Value any
}

// Record 是传给 FormatFunc 的一条完整日志记录。
type Record struct {
	Time  time.Time
	Level Level
	Msg   string
	Attrs []Attr
}

// FormatFunc 把一条日志记录渲染成文本；返回空串表示丢弃该条日志。
//
// Rei 的使用方可以通过它完全自定义日志格式（文本、JSON、脱敏、裁剪等）。
type FormatFunc func(Record) string

// Logger 是宿主可注入的最小结构化日志接口。
//
// 每个方法接收一条消息和交替的 key-value 参数：
//
//	l.Warn("session closed", "session", id)
//
// *slog.Logger 天然满足该接口；其他日志库只需适配这四个方法。
type Logger interface {
	Debug(msg string, keysAndValues ...any)
	Info(msg string, keysAndValues ...any)
	Warn(msg string, keysAndValues ...any)
	Error(msg string, keysAndValues ...any)
}

var _ Logger = (*slog.Logger)(nil)

var nop Logger = slog.New(slog.DiscardHandler)

type loggerBox struct{ l Logger }

var defaultLogger atomic.Pointer[loggerBox]

// Nop 返回丢弃全部输出的默认 logger。
func Nop() Logger { return nop }

// OrNop 返回 l；当 l 为 nil 时返回 Nop()。
func OrNop(l Logger) Logger {
	if l == nil {
		return Nop()
	}
	return l
}

// Default 返回进程级默认 logger；未调用 SetDefault 时为 Nop()。
func Default() Logger {
	if b := defaultLogger.Load(); b != nil && b.l != nil {
		return b.l
	}
	return Nop()
}

// SetDefault 设置进程级默认 logger；传入 nil 恢复静默。
func SetDefault(l Logger) {
	if l == nil {
		defaultLogger.Store(nil)
		return
	}
	defaultLogger.Store(&loggerBox{l: l})
}

type loggerContextKey struct{}

// WithContext 把 logger 绑定到 ctx。l 为 nil 或 ctx 为 nil 时原样返回。
func WithContext(ctx context.Context, l Logger) context.Context {
	if ctx == nil || l == nil {
		return ctx
	}
	return context.WithValue(ctx, loggerContextKey{}, l)
}

// FromContext 返回 ctx 中的 logger；没有时返回 Default()。
func FromContext(ctx context.Context) Logger {
	if ctx != nil {
		if l, ok := ctx.Value(loggerContextKey{}).(Logger); ok && l != nil {
			return l
		}
	}
	return Default()
}

// FromContextOr 返回 ctx 中的 logger；没有时返回 fallback；仍为 nil 时返回 Default()。
func FromContextOr(ctx context.Context, fallback Logger) Logger {
	if ctx != nil {
		if l, ok := ctx.Value(loggerContextKey{}).(Logger); ok && l != nil {
			return l
		}
	}
	if fallback != nil {
		return fallback
	}
	return Default()
}

// OrDefault 返回 l；l 为 nil 时返回 Default()。
func OrDefault(l Logger) Logger {
	if l != nil {
		return l
	}
	return Default()
}

// Clip 截断过长的日志字段，避免把大段正文或上游响应写入日志。
func Clip(s string, limit int) string {
	if limit <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) <= limit {
		return s
	}
	return string(r[:limit]) + "..."
}

// DefaultFormat 是 NewWriter 未指定 format 时使用的文本格式：
//
//	2006-01-02T15:04:05Z [WARN] [FuncName] message, key=value
func DefaultFormat(r Record) string {
	var b strings.Builder
	b.WriteString(r.Time.Format(time.RFC3339))
	b.WriteString(" [")
	b.WriteString(string(r.Level))
	b.WriteString("] ")
	b.WriteString(r.Msg)
	for _, a := range r.Attrs {
		b.WriteString(", ")
		b.WriteString(a.Key)
		b.WriteString("=")
		b.WriteString(fmt.Sprint(a.Value))
	}
	return b.String()
}

// NewWriter 返回写入 w 的 Logger；format 为 nil 时使用 DefaultFormat。
// 传入自定义 FormatFunc 即可完全控制日志格式；w 为 nil 时丢弃输出。
func NewWriter(w io.Writer, format FormatFunc) Logger {
	if w == nil {
		w = io.Discard
	}
	if format == nil {
		format = DefaultFormat
	}
	return &writerLogger{w: w, format: format}
}

type writerLogger struct {
	mu     sync.Mutex
	w      io.Writer
	format FormatFunc
}

var _ Logger = (*writerLogger)(nil)

func (l *writerLogger) Debug(msg string, keysAndValues ...any) {
	l.write(LevelDebug, msg, keysAndValues)
}

func (l *writerLogger) Info(msg string, keysAndValues ...any) {
	l.write(LevelInfo, msg, keysAndValues)
}

func (l *writerLogger) Warn(msg string, keysAndValues ...any) {
	l.write(LevelWarn, msg, keysAndValues)
}

func (l *writerLogger) Error(msg string, keysAndValues ...any) {
	l.write(LevelError, msg, keysAndValues)
}

func (l *writerLogger) write(level Level, msg string, kv []any) {
	rec := Record{
		Time:  time.Now(),
		Level: level,
		Msg:   msg,
		Attrs: attrsFromArgs(kv),
	}
	line := l.format(rec)
	if line == "" {
		return
	}
	if !strings.HasSuffix(line, "\n") {
		line += "\n"
	}
	l.mu.Lock()
	_, _ = io.WriteString(l.w, line)
	l.mu.Unlock()
}

func attrsFromArgs(kv []any) []Attr {
	if len(kv) == 0 {
		return nil
	}
	out := make([]Attr, 0, (len(kv)+1)/2)
	for i := 0; i < len(kv); i += 2 {
		key, ok := kv[i].(string)
		if !ok {
			key = fmt.Sprint(kv[i])
		}
		val := any("(MISSING)")
		if i+1 < len(kv) {
			val = kv[i+1]
		}
		out = append(out, Attr{Key: key, Value: val})
	}
	return out
}
