package cache

import "testing"

// TestPurgePrefixesCoversOptsKeys 守住 PurgePrefixes 与实际 key 布局的对齐:
// 任何 OptsKey 生成的 key 必须被"全清"前缀与对应"资源清"前缀同时覆盖。
// 若有人改了 key 布局却没改 PurgePrefixes, 这里会红 —— 而不是等后台按钮"时灵时不灵"。
func TestPurgePrefixesCoversOptsKeys(t *testing.T) {
	key := OptsKey("anime", "used_tags")

	all := PurgePrefixes("")
	if len(all) == 0 || !hasPrefix(key, all) {
		t.Errorf("全清前缀 %v 覆盖不到 key %q", all, key)
	}
	scoped := PurgePrefixes("anime")
	if len(scoped) == 0 || !hasPrefix(key, scoped) {
		t.Errorf("资源清前缀 %v 覆盖不到 key %q", scoped, key)
	}
	// 反向: anime 的清除不能误伤 drama 的 key
	other := OptsKey("drama", "used_tags")
	if hasPrefix(other, scoped) {
		t.Errorf("清 anime 的前缀 %v 误伤了 drama 的 key %q", scoped, other)
	}
}

func hasPrefix(key string, prefixes []string) bool {
	for _, p := range prefixes {
		if len(key) >= len(p) && key[:len(p)] == p {
			return true
		}
	}
	return false
}
