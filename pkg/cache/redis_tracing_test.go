package cache

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/redis/go-redis/extra/redisotel/v9"
	"github.com/redis/go-redis/v9"
	"go.opentelemetry.io/otel/attribute"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"

	"github.com/bukahou/geass/pkg/redistarget"
)

// valueSentinel 是缓存写入的值: 段里出现它 = 缓存内容泄漏进了链路。
// ⚠️ 必须是纯 ASCII: redisotel 记命令全文时把非 ASCII 参数转成十六进制, 中文哨兵会让阳性对照找不到它。
const valueSentinel = "cache-value-5b1e9d"

// unreachable 无人监听: 命令必然失败, 但段照样产生 —— 测试不依赖真 Redis。
var unreachable = redistarget.Target{Kind: string(redistarget.KindRedis), URL: "redis://127.0.0.1:1/0"}

func redisSpanRecorder(t *testing.T) (*tracetest.SpanRecorder, *sdktrace.TracerProvider) {
	t.Helper()
	rec := tracetest.NewSpanRecorder()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(rec))
	t.Cleanup(func() { _ = tp.Shutdown(context.Background()) })
	return rec, tp
}

func spansNamed(rec *tracetest.SpanRecorder, name string) []sdktrace.ReadOnlySpan {
	var out []sdktrace.ReadOnlySpan
	for _, s := range rec.Ended() {
		if s.Name() == name {
			out = append(out, s)
		}
	}
	return out
}

func hasAttr(s sdktrace.ReadOnlySpan, key attribute.Key) bool {
	for _, kv := range s.Attributes() {
		if kv.Key == key {
			return true
		}
	}
	return false
}

// ⭐ 开了 Redis 段: 每条命令一段 client span, 挂在请求段下; 不带命令全文 (缓存的值会整个写进去),
// 也不带调用方位置 (经本包封装, 永远指向 redis.go, 没有信息量)。
func TestRedis_命令段不带值与调用方位置(t *testing.T) {
	rec, tp := redisSpanRecorder(t)
	c, err := newRedisCacheWith(unreachable, tp)
	if c == nil {
		t.Fatalf("连不上时也应返回可用的 cache: %v", err)
	}
	t.Cleanup(func() { _ = c.Close() })

	ctx, parent := tp.Tracer("test").Start(context.Background(), "请求")
	c.Set(ctx, "media:k", []byte(valueSentinel), time.Minute)
	parent.End()

	sets := spansNamed(rec, "set")
	if len(sets) != 1 {
		t.Fatalf("应有 1 段 set, 实际 %d 段 (全部: %d)", len(sets), len(rec.Ended()))
	}
	s := sets[0]
	if s.SpanKind() != trace.SpanKindClient {
		t.Errorf("段类型 = %v, 期望 client", s.SpanKind())
	}
	if s.Parent().SpanID() != parent.SpanContext().SpanID() {
		t.Error("Redis 段没有挂在请求段下面")
	}
	for _, kv := range s.Attributes() {
		if strings.Contains(kv.Value.Emit(), valueSentinel) {
			t.Errorf("属性 %s 带了缓存的值: %s", kv.Key, kv.Value.Emit())
		}
	}
	for _, key := range []attribute.Key{"db.statement", "db.query.text", "code.function", "code.function.name", "code.filepath", "code.file.path"} {
		if hasAttr(s, key) {
			t.Errorf("不应带 %s", key)
		}
	}
	if !hasAttr(s, "db.system") && !hasAttr(s, "db.system.name") {
		t.Error("应带 db.system (平台据此认出 Redis 依赖)")
	}
}

// 阳性对照: redisotel 默认 (带语句) 时, 同一条 SET 的段必然带上值 —— 证明上一条的「没有」是关掉的结果。
func TestRedis_阳性对照_默认带命令全文(t *testing.T) {
	rec, tp := redisSpanRecorder(t)
	opt, err := redis.ParseURL(unreachable.URL)
	if err != nil {
		t.Fatal(err)
	}
	client := redis.NewClient(opt)
	t.Cleanup(func() { _ = client.Close() })
	if err := redisotel.InstrumentTracing(client, redisotel.WithTracerProvider(tp)); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	_ = client.Set(ctx, "media:k", valueSentinel, time.Minute).Err()

	sets := spansNamed(rec, "set")
	if len(sets) != 1 {
		t.Fatalf("应有 1 段 set, 实际 %d 段", len(sets))
	}
	var leaked bool
	for _, kv := range sets[0].Attributes() {
		leaked = leaked || strings.Contains(kv.Value.Emit(), valueSentinel)
	}
	if !leaked {
		t.Error("默认设置下段应带命令全文 (含值)")
	}
}

// 没开 Redis 段: 一段都不出。
func TestRedis_没开时不出段(t *testing.T) {
	rec, tp := redisSpanRecorder(t)
	c, _ := newRedisCacheWith(unreachable, nil)
	if c == nil {
		t.Fatal("连不上时也应返回可用的 cache")
	}
	t.Cleanup(func() { _ = c.Close() })

	ctx, parent := tp.Tracer("test").Start(context.Background(), "请求")
	c.Set(ctx, "media:k", []byte(valueSentinel), time.Minute)
	parent.End()
	if n := len(rec.Ended()); n != 1 {
		t.Errorf("只应有请求段 1 段, 实际 %d 段", n)
	}
}
