package shared

import (
	"context"
	"slices"
	"testing"

	"github.com/bukahou/geass/internal/contractenum"
	"github.com/bukahou/geass/pkg/permission"
)

// 契约枚举 PermissionKey 与 pkg/permission 的词表一一对应 (前端的值由契约生成)。
func TestPermissionEnumMatchesVocabulary(t *testing.T) {
	var contract []string
	for _, value := range contractenum.Values(t, "PermissionKey") {
		contract = append(contract, value)
	}
	registered := permission.Values()
	slices.Sort(contract)
	slices.Sort(registered)
	if !slices.Equal(contract, registered) {
		t.Fatalf("契约 PermissionKey = %v, 登记的权限 = %v", contract, registered)
	}
}

// HasPermission 与 permission.Set.Has 是同一条规则: 每一种持有组合、每一个被问的值都答得一样。
func TestHasPermissionFollowsSet(t *testing.T) {
	asked := append(permission.Values(), "", "content", "content:", "content:*", "*:adult", "content:adult:extra", "node:drain")
	for mask := range 1 << len(asked) {
		var held []string
		for i, value := range asked {
			if mask&(1<<i) != 0 {
				held = append(held, value)
			}
		}
		ctx, set := WithPermissionSet(context.Background(), held...), permission.NewSet(held)
		for _, value := range asked {
			if value == "" {
				continue // 空串不是权限值; 权限头里的空项会被忽略
			}
			if got, want := HasPermission(ctx, value), set.Has(value); got != want {
				t.Fatalf("持有 %q 问 %q: HasPermission = %v, permission.Set.Has = %v", held, value, got, want)
			}
		}
	}
}
