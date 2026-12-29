package logx

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"strings"
	"testing"
)

func TestSlogLoggerSatisfiesLogger(t *testing.T) {
	var buf bytes.Buffer
	var l Logger = slog.New(slog.NewTextHandler(&buf, nil))
	l.Warn("hello", "k", "v")
	if !strings.Contains(buf.String(), "hello") || !strings.Contains(buf.String(), "k=v") {
		t.Fatalf("slog.Logger 应满足 Logger 契约：%q", buf.String())
	}
}

func TestNewWriterCustomFormat(t *testing.T) {
	var buf bytes.Buffer
	format := func(r Record) string {
		parts := []string{string(r.Level), r.Msg}
		for _, a := range r.Attrs {
			parts = append(parts, fmt.Sprintf("%s=%v", a.Key, a.Value))
		}
		return strings.Join(parts, "|")
	}
	l := NewWriter(&buf, format)
	l.Warn("persist failed", "session", "s1", "retries", 2)
	if got := strings.TrimSpace(buf.String()); got != "WARN|persist failed|session=s1|retries=2" {
		t.Fatalf("自定义格式输出 = %q", got)
	}
}

func TestNewWriterDefaultFormat(t *testing.T) {
	var buf bytes.Buffer
	NewWriter(&buf, nil).Info("started", "session", "s1")
	out := buf.String()
	if !strings.Contains(out, "[INFO] started, session=s1") {
		t.Fatalf("默认格式输出 = %q", out)
	}
}

func TestNewWriterEmptyFormatDrops(t *testing.T) {
	var buf bytes.Buffer
	NewWriter(&buf, func(Record) string { return "" }).Error("dropped", "k", "v")
	if buf.Len() != 0 {
		t.Fatalf("formatter 返回空串时应丢弃日志：%q", buf.String())
	}
}

func TestOrNop(t *testing.T) {
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))
	defer slog.SetDefault(prev)

	got := OrNop(nil)
	if got == nil {
		t.Fatal("nil 应返回非 nil 的 Nop logger")
	}
	got.Error("should not appear", "k", "v")
	if buf.Len() != 0 {
		t.Fatalf("Nop logger 不应写全局默认 logger：%q", buf.String())
	}

	custom := slog.New(slog.NewTextHandler(&buf, nil))
	if OrNop(custom) != custom {
		t.Fatal("注入的 logger 应原样返回")
	}
}

func TestDefaultAndSetDefault(t *testing.T) {
	prev := Default()
	defer SetDefault(prev)

	var buf bytes.Buffer
	custom := slog.New(slog.NewTextHandler(&buf, nil))
	SetDefault(custom)
	if Default() != custom {
		t.Fatal("SetDefault 后 Default 应返回注入 logger")
	}
	FromContext(context.Background()).Info("global-message")
	if !strings.Contains(buf.String(), "global-message") {
		t.Fatalf("无 context logger 时应回退到 Default：%q", buf.String())
	}

	SetDefault(nil)
	if Default() != Nop() {
		t.Fatal("SetDefault(nil) 应恢复 Nop")
	}
}

func TestContextLoggerOverridesFallback(t *testing.T) {
	var buf bytes.Buffer
	ctxLogger := slog.New(slog.NewTextHandler(&buf, nil))
	ctx := WithContext(context.Background(), ctxLogger)

	if got := FromContext(ctx); got != ctxLogger {
		t.Fatal("FromContext 应返回 context 中的 logger")
	}
	if got := FromContextOr(ctx, Nop()); got != ctxLogger {
		t.Fatal("FromContextOr 应优先返回 context 中的 logger")
	}

	fallback := slog.New(slog.NewTextHandler(&buf, nil))
	FromContextOr(context.Background(), fallback).Warn("fallback-message")
	if !strings.Contains(buf.String(), "fallback-message") {
		t.Fatalf("无 context logger 时应使用 fallback：%q", buf.String())
	}
}
