package mediatype

import (
	"slices"
	"testing"

	"github.com/bukahou/geass/internal/contractenum"
)

func TestKindsAreDistinct(t *testing.T) {
	names, publics := map[string]bool{}, map[string]bool{}
	for _, k := range All() {
		if k.Name == "" || k.PublicName == "" || names[k.Name] || publics[k.PublicName] {
			t.Errorf("%+v: 两种写法都要有, 且各自不重复", k)
		}
		names[k.Name], publics[k.PublicName] = true, true
		if got, ok := Find(k.Name); !ok || got != k {
			t.Errorf("按类型名找不到 %+v", k)
		}
		if got, ok := FindPublic(k.PublicName); !ok || got != k {
			t.Errorf("按对外名找不到 %+v", k)
		}
	}
}

// 两种写法不能混着认: 认了的话, 漏翻译的地方就再也暴露不出来。
func TestFindDoesNotMixSpellings(t *testing.T) {
	if _, ok := Find("uraanime"); ok {
		t.Error("对外的写法不该当成类型名")
	}
	if _, ok := FindPublic(UraAnime); ok {
		t.Error("类型名不该当成对外的写法")
	}
	for _, unknown := range []string{"", "nope"} {
		if _, ok := Find(unknown); ok {
			t.Errorf("%q 不该找得到", unknown)
		}
		if _, ok := FindPublic(unknown); ok {
			t.Errorf("%q 不该找得到", unknown)
		}
	}
}

// 哪几类私密写成期望值再核对一遍: 改错一个字就是让私密内容出现在公开空间里。
func TestPrivateKinds(t *testing.T) {
	want := []string{"av", "ura_anime", "threed", "clip", "voice"}
	var got []string
	for _, k := range Private() {
		got = append(got, k.Name)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("私密类型 = %v, 应为 %v; 是有意改的话, 网关的私密前缀配置也要一起改", got, want)
	}
}

// All 返回的是副本, 调用方改它不影响登记。
func TestAllReturnsCopy(t *testing.T) {
	All()[0].Private = true
	if All()[0].Private {
		t.Fatal("改返回值影响到了登记")
	}
}

// 对外契约的枚举与登记一一对应: 契约多一个 = 客户端传了只能得到 400; 少一个 = 客户端收到不认识的值。
func TestContractEnumMatchesKinds(t *testing.T) {
	var contract, registered []string
	for _, value := range contractenum.Values(t, "MediaType") {
		contract = append(contract, value)
	}
	for _, k := range All() {
		registered = append(registered, k.PublicName)
	}
	slices.Sort(contract)
	slices.Sort(registered)
	if !slices.Equal(contract, registered) {
		t.Fatalf("契约 MediaType = %v, 登记的对外名 = %v", contract, registered)
	}
}
