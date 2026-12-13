package threed

import "testing"

// 「最近更新」顺序与每项的最新日期取哪一列: created_at (3D 的发布日不可靠 (网友作品大多没有))。
// 改这一列会改变目录页「最近更新」的顺序与每项显示的日期。
func Test最近更新的日期列(t *testing.T) {
	if facetSource.LatestExpr != "created_at" {
		t.Fatalf("最近更新应按 created_at, 实际 %q", facetSource.LatestExpr)
	}
}
