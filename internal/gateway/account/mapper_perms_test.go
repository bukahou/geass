package account

import "testing"

// ⭐ TestEmptyIfNil_空权限必须是空数组而不是 null
//
// protojson 会【整个省略】空的 repeated 字段 → Go 侧是 nil → JSON 里是 null。
// 而契约里 permissions 是 required。
//
// ⚠️ 更要紧的是语义: null 会诱使前端写 `if (!permissions)`,
// 把「这个用户没有任何权限」和「没拿到数据」合并成同一个分支 ——
// 而这两者的正确处置【相反】: 前者按无权限渲染, 后者应当报错或重试。
func TestEmptyIfNil_空权限必须是空数组而不是null(t *testing.T) {
	got := emptyIfNil(nil)
	if got == nil {
		t.Fatal("nil 没有被归一成空数组 —— JSON 里会是 null, 违反 required 契约")
	}
	if len(got) != 0 {
		t.Errorf("期望长度 0, 得到 %d", len(got))
	}

	// 非空的原样返回, ⛔ 不得复制或重排。
	in := []string{"content:adult", "user:manage"}
	out := emptyIfNil(in)
	if len(out) != 2 || out[0] != in[0] || out[1] != in[1] {
		t.Errorf("非空切片被改动了: %v → %v", in, out)
	}
}
