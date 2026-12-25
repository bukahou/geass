package testdb

import "testing"

// WalkPages 按「上一页最后一项的位置」一页一页翻到底, 返回翻到的全部各项 (按翻到的顺序)。
// fetch 取一页 (after 为 nil = 第一页), between 每翻完一整页做一次 (在这里增减、改动列表里的项), 可以为 nil。
// 一页没拿满就是最后一页 —— 与网关给不给 nextCursor 的判据相同。翻到 maxPages 页还没完就判失败。
func WalkPages[Item, Position any](t testing.TB, size, maxPages int,
	fetch func(after *Position) ([]Item, *Position, error), between func(page int, got []Item)) []Item {
	t.Helper()
	var all []Item
	var after *Position
	for page := 1; ; page++ {
		if page > maxPages {
			t.Fatalf("翻不完: 已经翻了 %d 页 %d 项", maxPages, len(all))
		}
		got, last, err := fetch(after)
		if err != nil {
			t.Fatalf("第 %d 页: %v", page, err)
		}
		if len(got) == 0 && last != nil {
			t.Fatalf("第 %d 页是空的, 不该有位置: %+v", page, last)
		}
		all = append(all, got...)
		if len(got) < size {
			return all
		}
		if last == nil {
			t.Fatalf("第 %d 页拿满了 %d 项, 没给最后一项的位置", page, size)
		}
		if between != nil {
			between(page, got)
		}
		after = last
	}
}
