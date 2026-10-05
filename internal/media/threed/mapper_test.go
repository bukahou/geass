package threed

import "testing"

// is_amateur 的判据是 source, ⛔ 不是 studio 空不空 ——
// 2026-10-05 数据整理后网友作品也填了作者名, 按旧判据 30 部会全部变成 false。
func TestIsAmateurFollowsSource(t *testing.T) {
	cases := []struct {
		name string
		row  Threed
		want bool
	}{
		{"网友作品 (有作者名)", Threed{Studio: "某作者", Source: "manual"}, true},
		{"FANZA 同人", Threed{Studio: "某社团", Source: "fanza_doujin"}, false},
		{"来源未知", Threed{Studio: ""}, false},
	}
	for _, c := range cases {
		if got := threedToProto(&c.row).GetIsAmateur(); got != c.want {
			t.Errorf("%s: is_amateur = %v, want %v", c.name, got, c.want)
		}
	}
}
