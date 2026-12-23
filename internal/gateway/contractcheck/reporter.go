package contractcheck

import (
	"context"
	"log/slog"
	"net/http"
	"sync"
	"time"
)

// EventViolation 不合契约的请求在日志里的 event, 按它统计。
const EventViolation = "gateway.contract_violation"

// mergeWindow 同一接口同一原因在这段时间里合并成一条。
const mergeWindow = 5 * time.Minute

// reportKey 合并计数的键: 每一项都取自契约或处理函数的状态码, 所以条数有限。
type reportKey struct {
	violation
	status int
}

// reporter 把不合契约的请求写成日志: 一种原因第一次出现时立即写 (带当次请求的链路), 之后只计数,
// 每个 mergeWindow 写一条。每条的 count 是自上一条以来的次数, 相加就是总数。
type reporter struct {
	logger *slog.Logger

	mu      sync.Mutex
	pending map[reportKey]int // 已经写过一条的原因 → 之后又来了几次
}

func newReporter(logger *slog.Logger) *reporter {
	return &reporter{logger: logger, pending: make(map[reportKey]int)}
}

func (p *reporter) record(ctx context.Context, status int, violations []violation) {
	for _, v := range violations {
		key := reportKey{violation: v, status: status}
		p.mu.Lock()
		count, reported := p.pending[key]
		if reported {
			count++
		}
		p.pending[key] = count
		p.mu.Unlock()
		if !reported {
			p.write(ctx, key, 1)
		}
	}
}

func (p *reporter) run(ctx context.Context) {
	ticker := time.NewTicker(mergeWindow)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			p.flush()
		}
	}
}

// flush 写出各原因累计的次数; 整个窗口没再出现的忘掉, 下次出现重新立即写。
func (p *reporter) flush() {
	p.mu.Lock()
	due := make(map[reportKey]int)
	for key, count := range p.pending {
		if count == 0 {
			delete(p.pending, key)
			continue
		}
		due[key] = count
		p.pending[key] = 0
	}
	p.mu.Unlock()
	for key, count := range due {
		p.write(context.Background(), key, count)
	}
}

func (p *reporter) write(ctx context.Context, key reportKey, count int) {
	// 处理函数照常答了的才值得看: 改成拦截后会多拦它。本来就会被拒绝的只作参考
	level := slog.LevelInfo
	if key.status < http.StatusBadRequest {
		level = slog.LevelWarn
	}
	p.logger.Log(ctx, level, "请求不符合契约: "+key.message(),
		"event", EventViolation,
		"route", key.route,
		"in", key.in,
		"field", key.field,
		"rule", key.rule,
		"status", key.status,
		"count", count)
}
