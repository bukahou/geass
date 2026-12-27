package repository

import (
	"testing"

	"github.com/bukahou/gokit/localauth"
	"github.com/bukahou/gokit/localauth/storetest"
	"gorm.io/gorm"

	"github.com/bukahou/geass/pkg/binuuid"
)

// 会话存储过 gokit/localauth 的契约测试 —— 守卫单测证明的是"存储语义正确则编排正确", 存储语义本身
// (轮换区分重放与失效、按归属吊销) 在这里验。无 GEASS_TEST_DB_DSN 时跳过。
//
// ⚠️ 契约用固定用户名, 工厂在每个子测试前后清掉它们, 不影响库里其它行。

// storetestUserIDs 把契约里的逻辑用户名映射成本仓的 UUID (user_sessions.user_id 是 binary(16))。
var storetestUserIDs = map[string]string{
	"u1":           "01a0ffff-0000-7000-8000-00000000f001",
	"u2":           "01a0ffff-0000-7000-8000-00000000f002",
	"someone-else": "01a0ffff-0000-7000-8000-00000000f003",
}

func storetestUserID(name string) string {
	id, ok := storetestUserIDs[name]
	if !ok {
		panic("storetest 用了未登记的逻辑用户名: " + name)
	}
	return id
}

func cleanStoretestRows(t *testing.T, db *gorm.DB) {
	t.Helper()
	var ids []binuuid.ID
	for _, s := range storetestUserIDs {
		id, _ := binuuid.Parse(s)
		ids = append(ids, id)
	}
	db.Exec("DELETE FROM user_sessions WHERE user_id IN ?", ids)
}

func TestSessionStore_满足契约(t *testing.T) {
	db := openTestDB(t)
	storetest.RunSessionStoreTests(t, func(t *testing.T) localauth.SessionStore {
		cleanStoretestRows(t, db)
		t.Cleanup(func() { cleanStoretestRows(t, db) })
		return NewSessionStore(db)
	}, storetest.SessionOptions{UserID: storetestUserID})
}
