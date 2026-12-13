package threed

import (
	"testing"

	"github.com/bukahou/geass/internal/media/shared"
)

// 「最近更新」顺序与每项的最新日期取哪一列: created_at (3D 的发布日不可靠 (网友作品大多没有))。
// 改这一列会改变目录页「最近更新」的顺序与每项显示的日期。
func Test最近更新的日期列(t *testing.T) {
	if facetSource.LatestExpr != shared.CreatedAtSiteDateSQL {
		t.Fatalf("最近更新应按入库日 (created_at 换成 JST 再取日, shared.CreatedAtSiteDateSQL), 实际 %q", facetSource.LatestExpr)
	}
}
