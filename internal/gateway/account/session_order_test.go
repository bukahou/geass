package account

import (
	"slices"
	"testing"
	"time"

	api "github.com/bukahou/geass/gen/openapi"
)

// 登录设备的顺序: 本机第一, 其余按最近活跃从近到远, 没有记录的排最后; 同样的保持下游给的先后。
func Test登录设备的顺序(t *testing.T) {
	at := func(minute int) *time.Time {
		v := time.Date(2000, 1, 1, 0, minute, 0, 0, time.UTC)
		return &v
	}
	items := []api.SessionItem{
		{Id: 1, LastActiveAt: at(10)},
		{Id: 2},
		{Id: 3, LastActiveAt: at(30)},
		{Id: 4, IsCurrent: true, LastActiveAt: at(5)},
		{Id: 5, LastActiveAt: at(30)},
		{Id: 6},
	}
	sortSessions(items)
	got := make([]int64, 0, len(items))
	for _, x := range items {
		got = append(got, int64(x.Id))
	}
	if want := []int64{4, 3, 5, 1, 2, 6}; !slices.Equal(got, want) {
		t.Errorf("顺序应为 %v, 实际 %v", want, got)
	}
}
