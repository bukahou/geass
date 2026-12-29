package repository

import (
	"context"
	"testing"
	"time"

	"github.com/bukahou/akasha/pkg/idp/account"
	"github.com/bukahou/akasha/pkg/idp/localaccount"

	"github.com/bukahou/geass/internal/testdb"
	"github.com/bukahou/geass/internal/user/model"
	"github.com/bukahou/geass/pkg/binuuid"
	"gorm.io/gorm"
)

func insertCounter(t *testing.T, db *gorm.DB, dim localaccount.CounterDimension, key string, count int, decayFrom time.Time) {
	t.Helper()
	err := db.Exec("INSERT INTO idp_local_counters (dimension, counter_key, fail_count, first_fail_at, decay_from) VALUES (?,?,?,?,?)",
		string(dim), []byte(key), count, decayFrom.Add(-time.Minute).Unix(), decayFrom.Unix()).Error
	if err != nil {
		t.Fatal(err)
	}
}

// 计数的键对账号: 几种写法、折叠的、验证过的邮箱、按编号的都认得是谁; 第三方账号、没验证的邮箱、不存在的名字对不上;
// 设备的与摘要的不取。次数与时刻照原样取出。
func TestListAccountCounters_键对账号(t *testing.T) {
	db, ctx := testdb.OpenIsolated(t, "users", "idp_local_counters"), context.Background()
	repo := NewAccountAdminRepository(db)
	alice, err := seedLocal(db)(ctx, "Alice", "alice@example.com", true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := seedLocal(db)(ctx, "bob", "bob@example.com", false); err != nil {
		t.Fatal(err)
	}
	social := insertAccount(t, db, model.User{Username: "social", Kind: model.KindThirdParty, Status: model.StatusActive})
	now := time.Now().Truncate(time.Second)
	want := map[string]account.UserID{
		"Alice": alice, "aLICE": alice, "alice@Example.com": alice, "\x00fold:alice": alice, "\x00fold:alice@example.com": alice, "\x00user:" + string(alice): alice,
		"bob@example.com": "", "social": "", "\x00user:" + social.ID.String(): "", "nobody": "", "Hunter2!": "", "\xff\xfe": "",
	}
	for key := range want {
		insertCounter(t, db, localaccount.CounterLoginAccount, key, 12, now)
	}
	insertCounter(t, db, localaccount.CounterLoginAccount, "\x00device:abc", 12, now)
	insertCounter(t, db, localaccount.CounterLoginAccount, "\x00sha256:abc", 12, now)
	insertCounter(t, db, localaccount.CounterLoginAccount, "alice", 12, now.Add(-2*time.Hour)) // 太早, 不取
	insertCounter(t, db, localaccount.CounterSendAddress, "Alice", 12, now)                    // 别的维
	insertCounter(t, db, localaccount.CounterLoginSource, "203.0.113.7", 60, now)

	rows, err := repo.ListAccountCounters(ctx, now.Add(-time.Hour), binuuid.Nil, 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != len(want) {
		t.Errorf("取到 %d 条, 期望 %d 条", len(rows), len(want))
	}
	for _, row := range rows {
		var got account.UserID
		if row.Account != nil {
			got = account.UserID(row.Account.ID.String())
		}
		if wanted, known := want[row.Key]; !known || got != wanted {
			t.Errorf("键 %q 对上了 %q, 期望 %q", row.Key, got, wanted)
		}
		if row.State.Count != 12 || !row.State.DecayFrom.Equal(now) || !row.State.FirstFailAt.Equal(now.Add(-time.Minute)) {
			t.Errorf("键 %q 的计数不对: %+v", row.Key, row.State)
		}
	}
	mine, err := repo.ListAccountCounters(ctx, now.Add(-time.Hour), mustParseID(t, string(alice)), 100)
	if err != nil || len(mine) != 6 {
		t.Errorf("只要一个人的: 得到 %d 条 (%v)", len(mine), err)
	}
	sources, err := repo.ListSourceCounters(ctx, now.Add(-time.Hour), 100)
	if err != nil || len(sources) != 1 || sources[0].Key != "203.0.113.7" || sources[0].State.Count != 60 {
		t.Errorf("来源的计数不对: %+v (%v)", sources, err)
	}
}
