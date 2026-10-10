package typefilter

import (
	"errors"
	"slices"
	"testing"
)

var valid = func(t string) bool { return t == "anime" || t == "av" }

func TestResolve(t *testing.T) {
	cases := []struct {
		name   string
		single string
		set    []string
		want   Filter
		err    error
	}{
		{"都不给 = 不过滤", "", nil, Filter{}, nil},
		{"单个合法", "anime", nil, Filter{Types: []string{"anime"}}, nil},
		{"单个非法照旧报错", "song", nil, Filter{}, ErrInvalidSingle},
		{"集合里不认识的忽略", "", []string{"anime", "voice", "anime"}, Filter{Types: []string{"anime"}}, nil},
		// ⭐ 过滤后为空必须是 Empty, ⛔ 不能退化成"不过滤" —— 那会把整个表返回给只要私密类型的请求
		{"集合全不认识 = 空页而不是全部", "", []string{"voice", "song"}, Filter{Empty: true}, nil},
		{"两者同时给报错", "anime", []string{"av"}, Filter{}, ErrBothGiven},
	}
	for _, c := range cases {
		got, err := Resolve(c.single, c.set, valid)
		if !errors.Is(err, c.err) || got.Empty != c.want.Empty || !slices.Equal(got.Types, c.want.Types) {
			t.Errorf("%s: got %+v / %v, want %+v / %v", c.name, got, err, c.want, c.err)
		}
	}
}
