package contractcheck

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	contract "github.com/bukahou/geass/api/openapi"
)

// 同一接口同一原因: 第一次立即写, 之后只计数, 到点写一条总数; 各条 count 相加等于发生的次数。
func TestMergeCounts(t *testing.T) {
	h := newHarness(t, contract.GatewayV2, ModeLog, nil)
	for range 100 {
		h.do("GET", "/api/v2/search?q=a&limit=999", "")
	}
	h.do("GET", "/api/v2/search?q=a&limit=0", "")   // 同一参数, 另一条
	h.do("GET", "/api/v2/me/history?limit=999", "") // 另一接口, 同一条
	if got := h.entries(t); len(got) != 3 {
		t.Fatalf("应写 3 条 (三种原因各一条), 得到 %d", len(got))
	}
	h.Flush()
	got := h.entries(t)
	if len(got) != 4 || got[3]["count"] != float64(99) || got[3]["field"] != "limit" || got[3]["rule"] != "maximum" {
		t.Fatalf("到点应补一条 count=99, 得到 %v", got[3:])
	}
	// 又过一个窗口没再出现: 不写空条; 再出现时重新立即写
	h.Flush()
	h.Flush()
	if n := len(h.entries(t)); n != 4 {
		t.Fatalf("没再发生不该写, 共 %d 条", n)
	}
	h.do("GET", "/api/v2/search?q=a&limit=999", "")
	if n := len(h.entries(t)); n != 5 {
		t.Errorf("再出现应立即写, 共 %d 条", n)
	}
}

// 合并的日志按窗口自动写出; ctx 结束后循环退出。
func TestRunFlushesPeriodically(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		out := &lockedBuffer{}
		p := newReporter(slog.New(slog.NewJSONHandler(out, nil)))
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan struct{})
		go func() { p.run(ctx); close(done) }()
		v := []violation{{route: "GET /x", in: "query", field: "a", rule: "maximum"}}
		for range 3 {
			p.record(ctx, http.StatusOK, v)
		}
		if n := out.lines(); n != 1 {
			t.Fatalf("窗口内应只有一条, 得到 %d", n)
		}
		time.Sleep(mergeWindow + time.Second)
		synctest.Wait()
		if n := out.lines(); n != 2 {
			t.Fatalf("过了一个窗口应有两条, 得到 %d", n)
		}
		cancel()
		<-done
	})
}

// 并发记录不丢数。
func TestConcurrentRecord(t *testing.T) {
	out := &lockedBuffer{}
	p := newReporter(slog.New(slog.NewJSONHandler(out, nil)))
	v := []violation{{route: "GET /x", in: "query", field: "a", rule: "maximum"}}
	var wg sync.WaitGroup
	for range 50 {
		wg.Go(func() {
			for range 200 {
				p.record(context.Background(), http.StatusOK, v)
			}
		})
	}
	for range 20 {
		p.flush()
	}
	wg.Wait()
	p.flush()
	total := 0
	for line := range strings.Lines(out.String()) {
		var e struct{ Count int }
		if err := json.Unmarshal([]byte(line), &e); err != nil {
			t.Fatal(err)
		}
		total += e.Count
	}
	if total != 50*200 {
		t.Errorf("各条 count 相加 %d, 应为 %d", total, 50*200)
	}
}

type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func (b *lockedBuffer) lines() int { return strings.Count(b.String(), "\n") }
