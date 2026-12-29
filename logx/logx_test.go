package logx

import (
	"bytes"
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
	if !strings.Contains(out, "[INFO] started") || !strings.Contains(out, "session=s1") {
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
