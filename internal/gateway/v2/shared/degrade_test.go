package shared

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"connectrpc.com/connect"

	api "github.com/bukahou/geass/gen/openapi/v2"
)

// ⭐ 一块内容都没有时: 有块取失败 → 返回那次失败; 只是「没有」(NotFound) 或都查成了 → 照旧答空。
// 有内容时永远不报错 (缺的那块省略)。
func Test取失败的块_只在一无所有时才算失败(t *testing.T) {
	ctx := context.Background()
	down := connect.NewError(connect.CodeUnavailable, errors.New("假故障"))
	missing := connect.NewError(connect.CodeNotFound, errors.New("作品 未找到"))
	for _, c := range []struct {
		name  string
		errs  []error
		items int
		want  error
	}{
		{"都查成了", nil, 0, nil},
		{"只有 NotFound", []error{missing}, 0, nil},
		{"有一块取失败", []error{missing, down}, 0, down},
		{"有一块取失败, 但有内容", []error{down}, 1, nil},
	} {
		var f Failures
		for _, err := range c.errs {
			f.AddSilent(ctx, "test", err)
		}
		if got := f.ErrIfEmpty(c.items); !errors.Is(got, c.want) || (got == nil) != (c.want == nil) {
			t.Errorf("%s: 应为 %v, 实际 %v", c.name, c.want, got)
		}
	}
}

// missing 的内容与顺序只由「缺了什么」决定, 与谁先失败无关; 同一类的合成一条、数量相加;
// 不说的 (AddSilent) 与「没有」(NotFound) 不在里面; 没有要说的整个字段省略 (nil)。
func Test没取到的块_合并与顺序(t *testing.T) {
	ctx := context.Background()
	down := connect.NewError(connect.CodeUnavailable, errors.New("假故障"))
	steps := []func(*Failures){
		func(f *Failures) { f.AddKind(ctx, "t", api.MissingKindUnspecified, down) },
		func(f *Failures) { f.AddItems(ctx, "t", api.MediaTypeDrama, 2, down) },
		func(f *Failures) { f.AddCollections(ctx, "t", 1, down) },
		func(f *Failures) { f.AddType(ctx, "t", api.MediaTypeSong, down) },
		func(f *Failures) { f.AddItems(ctx, "t", api.MediaTypeAnime, 1, down) },
		func(f *Failures) { f.AddKind(ctx, "t", api.MissingKindActresses, down) },
		func(f *Failures) { f.AddItems(ctx, "t", api.MediaTypeDrama, 3, down) },
		func(f *Failures) { f.AddType(ctx, "t", api.MediaTypeAnime, down) },
		func(f *Failures) { f.AddType(ctx, "t", api.MediaTypeAnime, down) },
		func(f *Failures) { f.AddSilent(ctx, "t", down) },
		func(f *Failures) {
			f.AddType(ctx, "t", api.MediaTypeMovie, connect.NewError(connect.CodeNotFound, errors.New("没有")))
		},
	}
	const want = `[{"domain":"public","kind":"mediaType","mediaType":"anime"},{"domain":"public","kind":"mediaType","mediaType":"song"},` +
		`{"count":1,"domain":"public","kind":"items","mediaType":"anime"},{"count":5,"domain":"public","kind":"items","mediaType":"drama"},` +
		`{"kind":"actresses"},{"count":1,"kind":"collections"},{"kind":"unspecified"}]`
	for start := range steps {
		var f Failures
		for i := range steps {
			steps[(start+i)%len(steps)](&f)
		}
		for range 2 { // 取两次得到同一份 (不改动已经记下的)
			if b, _ := json.Marshal(f.Missing()); string(b) != want {
				t.Fatalf("从第 %d 步开始: 应为\n%s\n实际\n%s", start, want, b)
			}
		}
	}

	var quiet Failures
	quiet.AddSilent(ctx, "t", down)
	if got := quiet.Missing(); got != nil {
		t.Errorf("不说的块不该出现在 missing 里: %+v", *got)
	}
	if quiet.ErrIfEmpty(0) == nil {
		t.Error("不说的块在一块内容都没有时仍算失败")
	}
}
