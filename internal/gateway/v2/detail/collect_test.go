package detail

import (
	"context"
	"testing"

	api "github.com/bukahou/geass/gen/openapi/v2"
)

// ⭐ 「能不能加入片单」= 片单收这一类 (library 说了算) 且是公开作品 (片单只展示公开作品); 访客与登录的人答案相同。
func Test加入片单_library说收且是公开作品才能(t *testing.T) {
	cases := map[string]struct {
		mediaType   api.MediaType
		collectable bool
		want        bool
	}{
		"公开类型, library 收":   {api.MediaTypeMovie, true, true},
		"专辑, library 收":     {api.MediaTypeAlbum, true, true},
		"公开类型, library 不收":  {api.MediaTypeSong, false, false},
		"私密类型, library 虽然收": {api.MediaTypeVoice, true, false},
		"私密类型 (两种写法不同的那一类)": {api.MediaTypeUraanime, true, false},
	}
	for name, c := range cases {
		for who, ctx := range map[string]context.Context{"访客": context.Background(), "登录": loggedIn()} {
			s, _ := (&Handler{lib: fakeLib{collectable: c.collectable}}).myState(ctx, c.mediaType, 1)
			if s == nil || s.CanCollect == nil || *s.CanCollect != c.want {
				t.Errorf("%s (%s): 应得 canCollect=%v, 实际 %+v", name, who, c.want, s)
			}
		}
	}
}

// ⭐ library 取不到: 不带这个字段 (客户端按不显示处理), ⛔ 不说成「不能」。
func Test加入片单_library取不到时缺失(t *testing.T) {
	s, _ := (&Handler{lib: fakeLib{down: true}, favorite: fakeFav{favoritable: true}}).myState(loggedIn(), api.MediaTypeMovie, 1)
	if s == nil {
		t.Fatal("别的下游取得到, myState 应在")
	}
	if s.CanCollect != nil || s.CanFollow != nil {
		t.Fatalf("library 取不到时两项都该缺失, 实际 %+v", s)
	}
}
