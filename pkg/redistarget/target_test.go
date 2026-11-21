package redistarget

import "testing"

func TestEnabled(t *testing.T) {
	for _, kind := range []string{"", "none", "noop", " none "} {
		if (Target{Kind: kind}).Enabled() {
			t.Errorf("kind=%q 应视为没配置", kind)
		}
	}
	for _, kind := range []string{"redis", "redis-sentinel", "rediss"} {
		if !(Target{Kind: kind}).Enabled() {
			t.Errorf("kind=%q 应视为配置了 (未知值交给 Validate 拒绝)", kind)
		}
	}
}

func TestValidate(t *testing.T) {
	ok := []Target{
		{Kind: "none", URL: "://不看"},
		{Kind: "redis", URL: "redis://127.0.0.1:6379/0"},
		{Kind: "redis-sentinel", MasterName: "m", SentinelAddrs: []string{" h:26379", ""}},
	}
	for _, tg := range ok {
		if err := tg.Validate(); err != nil {
			t.Errorf("%+v 应通过, 得到 %v", tg, err)
		}
	}
	bad := []Target{
		{Kind: "redis", URL: "://不是个URL"},
		{Kind: "redis-sentinel", MasterName: " ", SentinelAddrs: []string{"h:26379"}},
		{Kind: "redis-sentinel", MasterName: "m", SentinelAddrs: []string{"", "  "}},
		{Kind: "memcached"},
	}
	for _, tg := range bad {
		if err := tg.Validate(); err == nil {
			t.Errorf("%+v 是配置错误, 却通过了校验", tg)
		}
	}
}

func TestAddrsSanitized(t *testing.T) {
	got := Target{SentinelAddrs: []string{"a:1", " b:2", "", "c:3 ", "  "}}.Addrs()
	want := []string{"a:1", "b:2", "c:3"}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
}
