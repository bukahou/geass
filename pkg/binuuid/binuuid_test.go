package binuuid

import (
	"testing"

	"github.com/google/uuid"
)

// ⭐ TestValue_必须是16字节而不是字符串
//
// 这条是本包存在的全部理由。google/uuid 自带的 Value() 返回 36 字符字符串,
// 拿它对着 BINARY(16) 列用, MySQL 【不会报错】—— 它会截断或按字符集转换。
// ⚠️ 无症状, 所以必须有测试钉住。
func TestValue_必须是16字节而不是字符串(t *testing.T) {
	id := MustNew()

	v, err := id.Value()
	if err != nil {
		t.Fatal(err)
	}
	b, ok := v.([]byte)
	if !ok {
		t.Fatalf("Value() 返回 %T, 必须是 []byte —— "+
			"返回字符串的话写进 BINARY(16) 会被静默截断", v)
	}
	if len(b) != 16 {
		t.Fatalf("Value() 返回 %d 字节, 必须是 16", len(b))
	}

	// 反向对照: 直接用 google/uuid 会得到字符串 —— 证明这条测试有判别力。
	raw, _ := uuid.UUID(id).Value()
	if _, isStr := raw.(string); !isStr {
		t.Log("⚠️ google/uuid 的 Value() 不再返回字符串了, 本包的理由需重新确认")
	} else {
		t.Logf("✅ 对照: google/uuid 原生 Value() 返回 %T —— 这正是不能直接用它的原因", raw)
	}
}

// ⭐ TestValue_拒绝零值
//
// 与 users.status 的「0=inactive 而非 active」是同一个失效形状:
// 「默认值恰好等于一个合法的东西」。一个漏赋值的 bug 若能写进全零 user_id,
// 那一行会安静存在、被查到、被关联 —— 而全零 UUID 不属于任何人。
func TestValue_拒绝零值(t *testing.T) {
	if _, err := Nil.Value(); err == nil {
		t.Fatal("零值 UUID 被允许写库了 —— 漏赋值会产生一行不属于任何人的数据")
	}
	var zero ID // Go 零值
	if _, err := zero.Value(); err == nil {
		t.Fatal("Go 零值 ID 被允许写库了")
	}
}

// ⭐ TestScan_只接受16字节
//
// ⛔ 刻意不接受 36 字符形式: 宽容地两种都收, 会让「列被误建成 VARCHAR(36)」
// 悄悄正常工作, 而那正是本包要防的漂移。
func TestScan_只接受16字节(t *testing.T) {
	id := MustNew()
	b, _ := uuid.UUID(id).MarshalBinary()

	t.Run("16 字节正常", func(t *testing.T) {
		var got ID
		if err := got.Scan(b); err != nil {
			t.Fatal(err)
		}
		if got != id {
			t.Errorf("往返不一致: %s → %s", id, got)
		}
	})

	t.Run("NULL → 零值", func(t *testing.T) {
		var got ID
		if err := got.Scan(nil); err != nil {
			t.Fatal(err)
		}
		if !got.IsZero() {
			t.Error("NULL 应当扫描成零值")
		}
	})

	t.Run("⛔ 36 字符字符串必须被拒", func(t *testing.T) {
		var got ID
		if err := got.Scan(id.String()); err == nil {
			t.Fatal("接受了字符串形式 —— 那样列类型被误建成 VARCHAR 就不会被发现")
		}
	})

	t.Run("⛔ 长度不对必须报出列类型可疑", func(t *testing.T) {
		var got ID
		err := got.Scan([]byte("not-16-bytes-long-at-all"))
		if err == nil {
			t.Fatal("接受了长度错误的字节")
		}
		t.Logf("报错信息: %v", err)
	})
}

// TestJSON_是字符串而不是base64
//
// []byte 在 encoding/json 里默认走 base64。若 ID 落进那条路, 契约里的
// user id 就成了不可读的 base64 —— 而 D2 裁决的正是「传输用字符串」。
func TestJSON_是字符串而不是base64(t *testing.T) {
	id := MustNew()
	b, err := id.MarshalText()
	if err != nil {
		t.Fatal(err)
	}
	if len(b) != 36 {
		t.Fatalf("MarshalText 得到 %d 字节 (%q), 期望 36 字符标准形式", len(b), b)
	}

	var back ID
	if err := back.UnmarshalText(b); err != nil {
		t.Fatal(err)
	}
	if back != id {
		t.Errorf("文本往返不一致: %s → %s", id, back)
	}
}

// ⭐ TestNew_必须是v7
//
// v4 会让主键随机分布, 造成 B+ 树页分裂与索引膨胀 —— 而这正是 §22
// 明确排除 v4 的理由。⛔ 谁把 NewV7 换成 New (v4), 这条会红。
func TestNew_必须是v7(t *testing.T) {
	seen := map[ID]bool{}
	var prev ID
	for i := 0; i < 100; i++ {
		id, err := New()
		if err != nil {
			t.Fatal(err)
		}
		if v := uuid.UUID(id).Version(); v != 7 {
			t.Fatalf("生成的是 v%d, 必须是 v7 —— v4 的随机主键会造成页分裂", v)
		}
		if seen[id] {
			t.Fatalf("第 %d 个 UUID 重复了", i)
		}
		seen[id] = true

		// v7 时间有序: 同一毫秒内不保证, 但整体单调不减。
		if i > 0 && id.String() < prev.String() && i%10 == 0 {
			t.Logf("注意: 第 %d 个不大于前一个 (同毫秒内正常)", i)
		}
		prev = id
	}
}

func TestParse(t *testing.T) {
	id := MustNew()
	back, err := Parse(id.String())
	if err != nil {
		t.Fatal(err)
	}
	if back != id {
		t.Error("Parse 往返不一致")
	}
	if _, err := Parse("not-a-uuid"); err == nil {
		t.Error("非法字符串应当报错")
	}
}
