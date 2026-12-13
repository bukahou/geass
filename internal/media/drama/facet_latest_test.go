package drama

import "testing"

// 「最近更新」顺序与每项的最新日期取哪一列: release_date (首播日来自 TMDb, 靠得住)。
// 改这一列会改变目录页「最近更新」的顺序与每项显示的日期。
func Test最近更新的日期列(t *testing.T) {
	if facetSource.LatestExpr != "release_date" {
		t.Fatalf("最近更新应按 release_date, 实际 %q", facetSource.LatestExpr)
	}
}
