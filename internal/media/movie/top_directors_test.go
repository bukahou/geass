package movie

import "testing"

// ⭐ 逗号多值每位各算一部; 同一格里重复写的只算一次 (FIND_IN_SET 对这一行也只命中一次)。
// 配图: 他评分最高 (同分 id 最大) 那部的横版剧照, 那部没有横版剧照取封面。
// 顺序 (count DESC, director ASC), 截到 limit。
func Test导演排名_计数挑图与顺序(t *testing.T) {
	rows := []directorRow{
		{ID: 1, Director: "诺兰", Rating: 8.1, BackdropURL: "b1", CoverURL: "c1"},
		{ID: 2, Director: "诺兰,乔纳森·诺兰", Rating: 8.6, BackdropURL: "", CoverURL: "c2"},
		{ID: 3, Director: "维伦纽瓦", Rating: 8.6, BackdropURL: "b3", CoverURL: "c3"},
		{ID: 4, Director: "维伦纽瓦", Rating: 8.6, BackdropURL: "b4", CoverURL: "c4"},
		{ID: 5, Director: "王家卫, 王家卫", Rating: 7.0, BackdropURL: "b5", CoverURL: "c5"},
	}
	got := topDirectors(rows, 0)
	want := []DirectorCount{
		{Director: "维伦纽瓦", Count: 2, Image: "b4"}, // 同分取 id 大的那部
		{Director: "诺兰", Count: 2, Image: "c2"},   // 评分最高那部没有横版剧照 → 封面
		{Director: "乔纳森·诺兰", Count: 1, Image: "c2"},
		{Director: "王家卫", Count: 1, Image: "b5"}, // 同一格写两次只算一部
	}
	if len(got) != len(want) {
		t.Fatalf("应有 %d 位, 实际 %+v", len(want), got)
	}
	// 同数时按名字升序: "维伦纽瓦" < "诺兰" (按 UTF-8 字节序), "乔纳森·诺兰" < "王家卫"
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("第 %d 位应是 %+v, 实际 %+v (全部: %+v)", i, want[i], got[i], got)
		}
	}
	if top := topDirectors(rows, 2); len(top) != 2 || top[1].Director != "诺兰" {
		t.Fatalf("limit=2 应截前两位, 实际 %+v", top)
	}
}

// used-* 清单与排名共用 splitTokens: 去空白、丢空项、去重。
func Test拆多值_去空白空项与重复(t *testing.T) {
	got := splitTokens(" A,B ,,A, C")
	if len(got) != 3 || got[0] != "A" || got[1] != "B" || got[2] != "C" {
		t.Fatalf("实际 %q", got)
	}
}
