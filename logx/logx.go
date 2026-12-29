// Package logx 定义 Rei 的结构化日志契约与默认实现。
package logx

import (
	"fmt"
	"io"
	"log/slog"
	"strings"
	"sync"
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

// Nop 返回丢弃全部输出的默认 logger。
func Nop() Logger { return nop }

// OrNop 返回 l；当 l 为 nil 时返回 Nop()。
func OrNop(l Logger) Logger {
	if l == nil {
		return Nop()
	}
	return l
}

// DefaultFormat 是 NewWriter 未指定 format 时使用的文本格式：
//
//	2006-01-02T15:04:05Z [WARN] message key=value
func DefaultFormat(r Record) string {
	var b strings.Builder
	b.WriteString(r.Time.Format(time.RFC3339))
	b.WriteString(" [")
	b.WriteString(string(r.Level))
	b.WriteString("] ")
	b.WriteString(r.Msg)
	for _, a := range r.Attrs {
		b.WriteString(" ")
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
