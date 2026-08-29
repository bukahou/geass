package verification

import (
	"errors"
	"strings"
	"testing"
)

// NewRedisSentinelStore 的参数校验必须在【建连之前】完成。
//
// 为什么值得测: 这两个参数配错了不会以"启动失败"的形式暴露 —— masterName 写错时
// Sentinel 会回答"不认识这个 master", 表现为连接超时; 地址表为空时 go-redis 会
// 拿着空列表反复重试。两种都会退化成"服务起来了但每次验证码都取不到",
// 而那在生产上的观感是【用户注册随机失败】—— 正是本次引入 Redis 要修的那个症状。
// 所以宁可在构造函数里直接拒绝, 也不要让它带着坏配置跑起来。
func TestNewRedisSentinelStoreRejectsBadArgs(t *testing.T) {
	cases := []struct {
		name       string
		masterName string
		addrs      []string
		wantSubstr string
	}{
		{
			name:       "master name 为空",
			masterName: "",
			addrs:      []string{"sentinel-0:26379"},
			wantSubstr: "master name",
		},
		{
			name:       "sentinel 地址表为空",
			masterName: "geass-redis",
			addrs:      nil,
			wantSubstr: "sentinel 地址",
		},
		{
			name:       "sentinel 地址表为空切片",
			masterName: "geass-redis",
			addrs:      []string{},
			wantSubstr: "sentinel 地址",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			store, err := NewRedisSentinelStore(tc.masterName, tc.addrs, 0, "geass:verify:")
			if err == nil {
				t.Fatalf("参数非法却构造成功了 (masterName=%q addrs=%v), 坏配置会一路带到生产",
					tc.masterName, tc.addrs)
			}
			if store != nil {
				t.Errorf("返回 error 时 store 应为 nil, 实际 %v", store)
			}
			if !strings.Contains(err.Error(), tc.wantSubstr) {
				t.Errorf("错误信息应含 %q 以便运维定位, 实际: %v", tc.wantSubstr, err)
			}
		})
	}
}

// 校验必须发生在拨号之前 —— 否则参数非法时会先卡满一个连接超时才报错,
// 让"配置写错"看起来像"Redis 挂了"。给一个必然不可达的地址, 若校验在前,
// 应立即返回参数错误而不是超时错误。
func TestSentinelArgValidationHappensBeforeDial(t *testing.T) {
	_, err := NewRedisSentinelStore("", []string{"203.0.113.1:26379"}, 0, "p:")
	if err == nil {
		t.Fatal("masterName 为空却没报错")
	}
	if strings.Contains(err.Error(), "ping") {
		t.Errorf("应先报参数错误再拨号, 实际先去连了: %v", err)
	}
}

// sanitizeAddrs 必须清掉空白与空项。
//
// 这三种输入都来自真实的 ConfigMap 写法, 且【都不会被 go-redis 当成配置错误】——
// 它会拿着畸形地址反复重试, 表现为验证码时有时无, 即用户注册随机失败。
// 引入 Sentinel 正是为了消灭该症状, 不该在接线处再造一个同样的坑。
func TestSanitizeAddrs(t *testing.T) {
	cases := []struct {
		name string
		in   []string
		want []string
	}{
		{"正常", []string{"a:26379", "b:26379"}, []string{"a:26379", "b:26379"}},
		{"逗号后带空格", []string{"a:26379", " b:26379", " c:26379"}, []string{"a:26379", "b:26379", "c:26379"}},
		{"中间多写逗号", []string{"a:26379", "", "c:26379"}, []string{"a:26379", "c:26379"}},
		{"尾随逗号", []string{"a:26379", ""}, []string{"a:26379"}},
		{"全是空项", []string{"", "  ", ""}, []string{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := sanitizeAddrs(tc.in)
			if len(got) != len(tc.want) {
				t.Fatalf("数量: 期望 %d 实际 %d (%#v)", len(tc.want), len(got), got)
			}
			for i := range got {
				if got[i] != tc.want[i] {
					t.Errorf("第 %d 项: 期望 %q 实际 %q", i, tc.want[i], got[i])
				}
			}
		})
	}
}

// 地址表全是空项时, 等同于没配 —— 必须拒绝构造, 而不是拿着空表去连。
func TestSentinelStoreRejectsAllBlankAddrs(t *testing.T) {
	_, err := NewRedisSentinelStore("geass-redis", []string{"", "   ", ""}, 0, "p:")
	if err == nil {
		t.Fatal("地址全为空白却构造成功了")
	}
	if !strings.Contains(err.Error(), "sentinel 地址") {
		t.Errorf("应报地址缺失, 实际: %v", err)
	}
}

// 配置错误必须与连接失败区分开 —— main 据此决定"降级启动"还是"拒绝启动"。
//
// 归类错了的后果很具体:
//   - 把配置错误当连接失败 → 服务带着错配置静默降级, 注册一直随机失败而无人知道
//   - 把连接失败当配置错误 → Redis 挂时 Pod 起不来, 连带登录一起不可用
func TestConfigErrorsAreNotUnavailable(t *testing.T) {
	cases := []struct {
		name string
		call func() (*RedisStore, error)
	}{
		{"URL 解析失败", func() (*RedisStore, error) { return NewRedisStore("://不是个URL", "p:") }},
		{"master name 为空", func() (*RedisStore, error) {
			return NewRedisSentinelStore("", []string{"h:26379"}, 0, "p:")
		}},
		{"sentinel 地址表为空", func() (*RedisStore, error) {
			return NewRedisSentinelStore("m", nil, 0, "p:")
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := tc.call()
			if err == nil {
				t.Fatal("配置错误却构造成功了")
			}
			if errors.Is(err, ErrUnavailable) {
				t.Errorf("配置错误不该归为 ErrUnavailable —— 那会让服务带着错配置降级启动: %v", err)
			}
		})
	}
}

// 连接失败必须归为 ErrUnavailable, 否则 main 会 os.Exit ——
// 而那意味着 Redis 挂掉时 user 服务起不来, 登录也一起没了。
func TestConnectionFailureIsUnavailable(t *testing.T) {
	// 127.0.0.1:1 是特权端口, 正常机器上无人监听 → 连接立即被拒
	_, err := NewRedisStore("redis://127.0.0.1:1/0", "p:")
	if err == nil {
		t.Skip("127.0.0.1:1 意外可连, 跳过")
	}
	if !errors.Is(err, ErrUnavailable) {
		t.Fatalf("连接失败必须归为 ErrUnavailable (main 据此降级而非退出), 实际: %v", err)
	}
}
