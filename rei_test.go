package rei

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"

	"github.com/tasohower/rei/core"
	"github.com/tasohower/rei/events"
	"github.com/tasohower/rei/logx"
	"github.com/tasohower/rei/provider"
	"github.com/tasohower/rei/session"
)

// fakeProvider 是最小可用的模型接入：一次调用只回一段正文然后结束。
type fakeProvider struct {
	text string
	err  error
}

func (f fakeProvider) Stream(_ context.Context, _ provider.Request) (provider.Stream, error) {
	if f.err != nil {
		return nil, f.err
	}
	return &fakeStream{chunks: []provider.Chunk{
		{Kind: provider.ChunkText, Text: f.text},
		{Kind: provider.ChunkDone, FinishReason: core.FinishStop},
	}}, nil
}

type fakeStream struct {
	chunks []provider.Chunk
	next   int
	closed int
}

func (s *fakeStream) Recv() (provider.Chunk, error) {
	if s.next >= len(s.chunks) {
		return provider.Chunk{}, io.EOF
	}
	chunk := s.chunks[s.next]
	s.next++
	return chunk, nil
}

func (s *fakeStream) Close() error {
	s.closed++
	return nil
}

func TestNewRequiresProvider(t *testing.T) {
	if _, err := New(); err == nil {
		t.Fatal("没有指定模型接入时应当报错")
	}
}

func TestNewRequiresModel(t *testing.T) {
	if _, err := New(WithProvider(fakeProvider{text: "hi"}, "")); err == nil {
		t.Fatal("没有指定模型名时应当报错")
	}
}

func TestNewRejectsBadOpenAIConfig(t *testing.T) {
	if _, err := New(WithOpenAI("", "key", "m")); err == nil {
		t.Fatal("BaseURL 为空时应当报错")
	}
}

func TestOptionErrorShortCircuits(t *testing.T) {
	// 第一个选项失败后，后面的 WithProvider 不应把配置「救回来」。
	_, err := New(WithOpenAI("", "key", "m"), WithProvider(fakeProvider{text: "hi"}, "m"))
	if err == nil {
		t.Fatal("选项阶段收集到的错误必须由 New 返回")
	}
}

func TestRunPrintsTextAndKeepsHistory(t *testing.T) {
	rt, err := New(
		WithProvider(fakeProvider{text: "你好，世界"}, "fake-model"),
		WithWorkspace(t.TempDir()),
		WithSessionID("test-session"),
	)
	if err != nil {
		t.Fatalf("New 失败：%v", err)
	}
	defer func() {
		if err := rt.Close(context.Background()); err != nil {
			t.Fatalf("Close 失败：%v", err)
		}
	}()

	if err := rt.Ask(context.Background(), "打个招呼"); err != nil {
		t.Fatalf("Ask 失败：%v", err)
	}

	var out bytes.Buffer
	if err := rt.Run(context.Background(), PrintText(&out)); err != nil {
		t.Fatalf("Run 失败：%v", err)
	}
	if got := out.String(); got != "你好，世界" {
		t.Fatalf("输出 = %q，期望 %q", got, "你好，世界")
	}

	history := rt.Session().History()
	if len(history) != 2 {
		t.Fatalf("历史长度 = %d，期望 2", len(history))
	}
	if history[0].Role != core.User || !strings.Contains(history[0].Text(), "打个招呼") {
		t.Fatalf("历史第一条应为用户消息，实际 %+v", history[0])
	}
	if history[1].Role != core.Assistant || !strings.Contains(history[1].Text(), "你好，世界") {
		t.Fatalf("历史第二条应为助手消息，实际 %+v", history[1])
	}
}

func TestPrintRendersToolLines(t *testing.T) {
	// Print 只是事件渲染，不依赖真实运行：直接喂事件断言格式。
	var out bytes.Buffer
	h := Print(&out)
	h(context.Background(), &events.ToolRunStart{Name: "bash", Arguments: "{}"})
	if !strings.Contains(out.String(), "[工具]") {
		t.Fatalf("Print 未渲染工具调用行：%q", out.String())
	}
}

func TestRunWithoutAskIsNoop(t *testing.T) {
	rt, err := New(WithProvider(fakeProvider{text: "x"}, "fake-model"))
	if err != nil {
		t.Fatalf("New 失败：%v", err)
	}
	defer func() { _ = rt.Close(context.Background()) }()
	if err := rt.Run(context.Background(), nil); err != nil {
		t.Fatalf("空队列的 Run 应当直接返回 nil：%v", err)
	}
}

func TestRunReturnsProviderError(t *testing.T) {
	rt, err := New(WithProvider(fakeProvider{err: errors.New("boom")}, "fake-model"))
	if err != nil {
		t.Fatalf("New 失败：%v", err)
	}
	defer func() { _ = rt.Close(context.Background()) }()

	if err := rt.Ask(context.Background(), "hi"); err != nil {
		t.Fatalf("Ask 失败：%v", err)
	}
	if err := rt.Run(context.Background(), nil); err == nil {
		t.Fatal("上游失败时 Run 应当返回错误")
	}
}

type failingStore struct{}

func (failingStore) Save(context.Context, session.Snapshot) error { return errors.New("磁盘满了") }
func (failingStore) Load(context.Context, string) (session.Snapshot, error) {
	return session.Snapshot{}, nil
}

func TestWithLoggerForwardsToSession(t *testing.T) {
	var buf bytes.Buffer
	rt, err := New(
		WithProvider(fakeProvider{text: "ok"}, "fake-model"),
		WithStore(failingStore{}),
		WithLogger(slog.New(slog.NewTextHandler(&buf, nil))),
	)
	if err != nil {
		t.Fatalf("New 失败：%v", err)
	}
	defer func() { _ = rt.Close(context.Background()) }()

	if err := rt.Ask(context.Background(), "hi"); err != nil {
		t.Fatalf("Ask 失败：%v", err)
	}
	if err := rt.Run(context.Background(), nil); err != nil {
		t.Fatalf("Run 失败：%v", err)
	}
	if out := buf.String(); !strings.Contains(out, "persist") {
		t.Fatalf("门面包未把 logger 传给会话：%q", out)
	}
}

func TestRuntimeLoggerPropagatesAcrossPackages(t *testing.T) {
	var buf bytes.Buffer
	rt, err := New(
		WithProvider(fakeProvider{text: "ok"}, "fake-model"),
		WithWorkspace(t.TempDir()),
		WithLogger(logx.NewWriter(&buf, nil)),
	)
	if err != nil {
		t.Fatalf("New 失败：%v", err)
	}
	defer func() { _ = rt.Close(context.Background()) }()

	if err := rt.Ask(context.Background(), "hi"); err != nil {
		t.Fatalf("Ask 失败：%v", err)
	}
	if err := rt.Run(context.Background(), nil); err != nil {
		t.Fatalf("Run 失败：%v", err)
	}
	out := buf.String()
	for _, want := range []string{
		"[New] runtime initialized",
		"[NewAgentLoop] agent loop initialized",
		"[Register] tool registered",
		"[New] session initialized",
		"[RunStream] run finished",
		"[Run] run finished",
		"[persist] checkpoint saved",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("日志缺少 %q：\n%s", want, out)
		}
	}
}
