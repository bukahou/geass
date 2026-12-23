package keywordguard

import (
	"container/list"
	"context"
	"log/slog"
	"net/http"
	"net/netip"
	"sync"
	"time"

	"golang.org/x/time/rate"

	"github.com/bukahou/geass/internal/gateway/middleware"
	"github.com/bukahou/geass/internal/gateway/shared"
)

const (
	// defaultMaxSources 同时记着多少个来源; 一条几百字节, 装满也只有几 MB。
	defaultMaxSources = 10_000
	// logInterval 同一件事 (某个来源被拦 / 取不到来源 IP) 多久记一条日志。
	logInterval = time.Minute
)

// sourceLimiter 每个来源一个令牌桶 (golang.org/x/time/rate)。
//
// 记录表按「最近搜过」排序, 两种情况会清: 安静到额度早已恢复满的 (清掉与留着没有区别);
// 装满时最久没动静的。一直在刷的来源总在最前面, 不会因为表满被挤出去而重新拿到额度。
type sourceLimiter struct {
	perSecond  rate.Limit
	burst      int
	maxSources int
	// idleAfter 多久没动静就清: 恢复满的时间 + 一个日志间隔 (让合并的拦截次数还来得及记下)
	idleAfter time.Duration
	now       func() time.Time

	mu       sync.Mutex
	bySource map[string]*list.Element
	recent   *list.List // *sourceState, 最前面 = 刚搜过
	// nextUnresolvedLog 下一次可以记「取不到来源 IP」的时刻
	nextUnresolvedLog time.Time
}

// sourceState 一个来源的额度与它的日志合并状态。
type sourceState struct {
	source   string
	tokens   *rate.Limiter
	lastSeen time.Time
	denied   int // 上一条日志之后拦了几次
	nextLog  time.Time
}

func newSourceLimiter(perMinute, burst int) *sourceLimiter {
	perSecond := float64(perMinute) / time.Minute.Seconds()
	refill := time.Duration(float64(burst) / perSecond * float64(time.Second))
	return &sourceLimiter{
		perSecond:  rate.Limit(perSecond),
		burst:      burst,
		maxSources: defaultMaxSources,
		idleAfter:  refill + logInterval,
		now:        time.Now,
		bySource:   make(map[string]*list.Element),
		recent:     list.New(),
	}
}

// admit 给这次搜索记一次; 放行返回 0, 太频繁返回还要等多久。
func (l *sourceLimiter) admit(ctx context.Context, r *http.Request) time.Duration {
	source := sourceOf(r)
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	if source == "" {
		l.logUnresolved(ctx, now)
		return 0
	}
	state := l.touch(source, now)
	if state.tokens.AllowN(now, 1) {
		return 0
	}
	l.logDenied(ctx, state, now)
	missing := 1 - state.tokens.TokensAt(now)
	return time.Duration(missing / float64(l.perSecond) * float64(time.Second))
}

// touch 取出 (没有就新建) 一个来源并排到最前面, 顺带清掉该清的。调用方持锁。
func (l *sourceLimiter) touch(source string, now time.Time) *sourceState {
	element, known := l.bySource[source]
	if known {
		l.recent.MoveToFront(element)
	} else {
		element = l.recent.PushFront(&sourceState{source: source, tokens: rate.NewLimiter(l.perSecond, l.burst)})
		l.bySource[source] = element
	}
	state := element.Value.(*sourceState)
	state.lastSeen = now
	for oldest := l.recent.Back(); oldest != nil; oldest = l.recent.Back() {
		stale := oldest.Value.(*sourceState)
		if len(l.bySource) <= l.maxSources && now.Sub(stale.lastSeen) <= l.idleAfter {
			break
		}
		l.recent.Remove(oldest)
		delete(l.bySource, stale.source)
	}
	return state
}

// logDenied 同一来源一个间隔记一条, 带这期间拦了几次 (每次的 429 另有访问日志)。⛔ 不记关键词。
func (l *sourceLimiter) logDenied(ctx context.Context, state *sourceState, now time.Time) {
	state.denied++
	if now.Before(state.nextLog) {
		return
	}
	slog.WarnContext(ctx, "搜索过于频繁, 已拒绝", "event", "search.rate_limited", "source", state.source, "denied", state.denied)
	state.denied, state.nextLog = 0, now.Add(logInterval)
}

// logUnresolved 取不到来源 IP 时放行, 一个间隔记一条。
//
// 经 Cloudflare 进来的请求必定带来源 IP, 客户端造不出「取不到」; 会走到这里的是没经过它的内部请求。
// ⛔ 不把它们算成同一个来源: 哪天这个头真的缺了, 所有访客会挤在一份额度里, 搜索整体停掉。
func (l *sourceLimiter) logUnresolved(ctx context.Context, now time.Time) {
	if now.Before(l.nextUnresolvedLog) {
		return
	}
	slog.WarnContext(ctx, "取不到来源 IP, 没登录的搜索这段时间不限频率", "event", "search.rate_limit_source_unresolved")
	l.nextUnresolvedLog = now.Add(logInterval)
}

func (l *sourceLimiter) size() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.bySource)
}

// sourceOf 这次请求算谁的: 登录的按用户编号 (网关验签后注入的), 没登录的按来源 IP。取不到返回空串。
//
// IPv6 按 /64 归并: 一个用户通常分到整个 /64, 按单个地址算等于没有限制。
func sourceOf(r *http.Request) string {
	if userID := r.Header.Get(middleware.MetadataKeyUserID); userID != "" {
		return "user:" + userID
	}
	raw, err := shared.LookupClientIP(r)
	if err != nil {
		return ""
	}
	addr, err := netip.ParseAddr(raw)
	if err != nil {
		return ""
	}
	addr = addr.Unmap()
	if addr.Is4() {
		return "ip:" + addr.String()
	}
	network, err := addr.Prefix(64)
	if err != nil {
		return ""
	}
	return "ip:" + network.String()
}
