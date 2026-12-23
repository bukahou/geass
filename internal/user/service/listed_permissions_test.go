package service

import (
	"slices"
	"testing"

	"github.com/bukahou/geass/pkg/permission"
)

// 每一项登记过的权限, 后台能不能给都要定下来: 要么在 listedPermissions 里 (带说明), 要么在这里写明为什么不列。
func TestEveryPermissionIsListedOrExplained(t *testing.T) {
	unlisted := map[string]string{
		permission.ContentManage: "没有任何地方在用",
		permission.All:           "不能在后台给, 有它的账号也不能在后台改",
	}
	var listed []string
	for _, p := range listedPermissions {
		listed = append(listed, p.value)
		if p.description == "" {
			t.Errorf("%s 没有说明", p.value)
		}
		if !permission.Known(p.value) {
			t.Errorf("%s 不是登记过的权限", p.value)
		}
	}
	for _, value := range permission.Values() {
		if slices.Contains(listed, value) == (unlisted[value] != "") {
			t.Errorf("%s: 要么列进 listedPermissions, 要么在这里写明为什么不列 (只能选一样)", value)
		}
	}
}
