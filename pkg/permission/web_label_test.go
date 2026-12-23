package permission

import (
	"encoding/json"
	"os"
	"testing"
)

// 网页个人信息页上的叫法与这里的一致: 同一项权限在主站与后台不能有两种说法。
// 网页的文案不从接口取 (还有日文), 所以直接核对文案文件; 全部权限的键是 all。
func TestWebLabelsMatch(t *testing.T) {
	text, err := os.ReadFile("../../web/messages/zh.json")
	if err != nil {
		t.Fatal(err)
	}
	var messages struct {
		Me struct {
			Perm map[string]string `json:"perm"`
		} `json:"me"`
	}
	if err := json.Unmarshal(text, &messages); err != nil {
		t.Fatal(err)
	}
	shown := messages.Me.Perm
	for _, value := range Values() {
		key := value
		if value == All {
			key = "all"
		}
		if shown[key] != Label(value) {
			t.Errorf("%s: 网页写「%s」, 后台写「%s」", value, shown[key], Label(value))
		}
	}
	if len(shown) != len(Values()) {
		t.Errorf("网页有 %d 条叫法, 登记的权限有 %d 项", len(shown), len(Values()))
	}
}
