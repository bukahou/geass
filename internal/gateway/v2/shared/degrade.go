package shared

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"sync"

	"connectrpc.com/connect"

	api "github.com/bukahou/geass/gen/openapi/v2"
)

// LogDegraded 记下「这一块取不到、按缺失处理」: 聚合端点里单个下游失败时整块省略而不报错 (失败不阻塞),
// 但必须留痕 —— 否则「查不到」与「没有」在日志里也分不出来。NotFound 是「没有」的正常结果, 不记。
func LogDegraded(ctx context.Context, where string, err error, attrs ...any) {
	code := connect.CodeOf(err)
	if code == connect.CodeNotFound {
		return
	}
	slog.WarnContext(ctx, "网关降级: 这一块按缺失处理",
		append([]any{"where", where, "code", code.String(), "err", err}, attrs...)...)
}

// Failures 收集一次聚合里取失败的块 (可并发调用; 零值可用)。
//
// 聚合端点的规则:
//   - 一块内容都没有时, 空的结果必须是真的空 —— 有块是取失败的就返回那次失败 (ErrIfEmpty),
//     ⛔ 不把「没查到东西」与「没查成」答成同一个空列表
//   - 有内容时缺的那块省略, 照常返回; 用户会因此以为「就这么多」的块要在响应里说出来 (Missing),
//     只是点缀的 (剧照、简介、标签名、封面堆、相关推荐少一组) 不说, 只留日志 (LogDegraded / AddSilent)
//
// ⭐ 响应里的 missing 字段只从这里产生, ⛔ 不在各 handler 里另拼。
type Failures struct {
	mu      sync.Mutex
	first   error
	missing []api.MissingPart
}

// AddType 一整类没取到。
func (f *Failures) AddType(ctx context.Context, where string, mt api.MediaType, err error) {
	f.add(ctx, where, err, &api.MissingPart{Kind: api.MissingKindMediaType, MediaType: &mt}, "media_type", string(mt))
}

// AddItems 这一页里 mt 这一类有 count 部没取到。
func (f *Failures) AddItems(ctx context.Context, where string, mt api.MediaType, count int, err error) {
	f.add(ctx, where, err, &api.MissingPart{Kind: api.MissingKindItems, MediaType: &mt, Count: &count}, "media_type", string(mt), "count", count)
}

// AddCollections 有 count 个内置片单没算出来。
func (f *Failures) AddCollections(ctx context.Context, where string, count int, err error) {
	f.add(ctx, where, err, &api.MissingPart{Kind: api.MissingKindCollections, Count: &count}, "count", count)
}

// AddKind 没有类型也没有数量可说的一块。
func (f *Failures) AddKind(ctx context.Context, where string, kind api.MissingKind, err error) {
	f.add(ctx, where, err, &api.MissingPart{Kind: kind})
}

// AddSilent 取失败、但不在响应里说的一块 (点缀, 或者已经由别的内容顶上); 一块内容都没有时仍算失败。
func (f *Failures) AddSilent(ctx context.Context, where string, err error, attrs ...any) {
	f.add(ctx, where, err, nil, attrs...)
}

// add 记一块取失败 (同 LogDegraded, 顺带留住第一个错误)。NotFound 是「没有」, 不算失败。
func (f *Failures) add(ctx context.Context, where string, err error, part *api.MissingPart, attrs ...any) {
	LogDegraded(ctx, where, err, attrs...)
	if connect.CodeOf(err) == connect.CodeNotFound {
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.first == nil {
		f.first = err
	}
	if part != nil {
		if part.MediaType != nil {
			domain := DomainOf(*part.MediaType)
			part.Domain = &domain
		}
		f.missing = append(f.missing, *part)
	}
}

// ErrIfEmpty items = 这次拿到的内容数。一个都没有、且有块取失败时返回那次失败; 其余情况 nil。
func (f *Failures) ErrIfEmpty(items int) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if items > 0 {
		return nil
	}
	return f.first
}

// missingKindOrder missing 里各种块的先后 (同一种里按类型的固定顺序) —— 与谁先失败无关, 同样的缺失总是同样的响应。
var missingKindOrder = []api.MissingKind{
	api.MissingKindMediaType, api.MissingKindItems, api.MissingKindActresses, api.MissingKindCollections, api.MissingKindUnspecified,
}

// Missing 响应里的 missing 字段; 没有要说的 → nil (整个字段省略)。同一种、同一类的合成一条, 数量相加。
func (f *Failures) Missing() *[]api.MissingPart {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.missing) == 0 {
		return nil
	}
	rank := func(p api.MissingPart) int {
		mt := -1
		if p.MediaType != nil {
			mt = slices.Index(allMediaTypes, *p.MediaType)
		}
		return slices.Index(missingKindOrder, p.Kind)*(len(allMediaTypes)+1) + mt + 1
	}
	parts := slices.Clone(f.missing)
	slices.SortStableFunc(parts, func(a, b api.MissingPart) int { return rank(a) - rank(b) })
	out := parts[:1]
	for _, p := range parts[1:] {
		last := &out[len(out)-1]
		if rank(*last) != rank(p) {
			out = append(out, p)
			continue
		}
		if p.Count != nil && last.Count != nil {
			sum := *last.Count + *p.Count
			last.Count = &sum
		}
	}
	return &out
}

// errMediaInfoUnavailable 下游说「作品信息这次没取到」(具体原因在下游的日志里)。
var errMediaInfoUnavailable = connect.NewError(connect.CodeUnavailable, errors.New("作品信息暂时没取到, 请稍后重试"))

// mediaInfoCarrier 个人层服务 (收藏 / 历史 / 日记) 列表里带作品信息的一条。
type mediaInfoCarrier interface {
	GetMediaType() string
	GetMediaId() int64
	GetMediaInfoFailed() bool
}

// AddUnfetched 按类型记下 items 里没取到作品信息的作品 (同一部只算一次)。
// 作品已经从片库删掉的不算 —— 下游用 media_info_failed 把两者分开。
func AddUnfetched[T mediaInfoCarrier](ctx context.Context, f *Failures, where string, items []T) {
	unfetched := map[api.MediaType]map[int64]struct{}{}
	for _, it := range items {
		mt := ContractMediaType(it.GetMediaType())
		if !it.GetMediaInfoFailed() || mt == "" { // 认不出类型的条目各处都跳过, 不算缺
			continue
		}
		if unfetched[mt] == nil {
			unfetched[mt] = map[int64]struct{}{}
		}
		unfetched[mt][it.GetMediaId()] = struct{}{}
	}
	for mt, ids := range unfetched {
		f.AddItems(ctx, where, mt, len(ids), errMediaInfoUnavailable)
	}
}
