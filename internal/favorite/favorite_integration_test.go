package favorite

import (
	"context"
	"testing"

	"gorm.io/gorm"

	"github.com/bukahou/geass/internal/cardmeta"
	client "github.com/bukahou/geass/internal/mediaclient"
	"github.com/bukahou/geass/internal/mediatype"
	"github.com/bukahou/geass/internal/testdb"
	"github.com/bukahou/geass/pkg/binuuid"
)

// 落库测试: 收藏表的 media_type 是 ENUM —— 白名单放开了而库里的枚举没跟上, 只有真写一次才看得见
// (内存假实现永远写得进去)。连库方式见 internal/testdb; 每个测试一个新 user_id, 结束只删它的行。

func newFavoriteTestUser(t *testing.T, db *gorm.DB) binuuid.ID {
	t.Helper()
	id, err := binuuid.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Where("user_id = ?", id).Delete(&Favorite{}).Error; err != nil {
			t.Errorf("清理测试行失败: %v", err)
		}
	})
	return id
}

// voiceInfoClient 给音声补一张卡 (其余类型只给标题), 记下被问到的类型。
type voiceInfoClient struct{ asked map[string]bool }

func (c voiceInfoClient) BatchGetByType(_ context.Context, mt string, ids []int64) (map[int64]*client.MediaInfo, error) {
	c.asked[mt] = true
	out := map[int64]*client.MediaInfo{}
	for _, id := range ids {
		info := &client.MediaInfo{ID: id, Title: mt + " 标题", MediaType: mt}
		if mt == mediatype.Voice {
			info.Meta = cardmeta.Meta{Author: "小烟", DurationSeconds: 1834}
		}
		out[id] = info
	}
	return out, nil
}

// ⭐ 音声收藏 (单位 = 单集): 写进库、出现在只看音声的收藏列表并补全卡片、取消后消失。
// 阳性对照: 同一个用户的动漫收藏照常写入与列出 (其它类型行为不变)。
func Test落库_音声收藏取消与列表(t *testing.T) {
	db := testdb.Open(t)
	ctx := context.Background()
	user := newFavoriteTestUser(t, db)
	mc := voiceInfoClient{asked: map[string]bool{}}
	svc := NewService(NewRepository(db), mc)

	if r, err := svc.Add(ctx, user, mediatype.Voice, 990604); err != nil || !r.IsFavorited || r.Unchanged {
		t.Fatalf("收藏音声应写入成功, 实际 %+v err=%v", r, err)
	}
	if r, err := svc.Add(ctx, user, mediatype.Anime, 990001); err != nil || !r.IsFavorited {
		t.Fatalf("对照: 收藏动漫应照常成功, 实际 %+v err=%v", r, err)
	}
	if r, err := svc.Check(ctx, user, mediatype.Voice, 990604); err != nil || !r.IsFavorited {
		t.Fatalf("收藏后查状态应是已收藏, 实际 %+v err=%v", r, err)
	}

	page, err := svc.List(ctx, user, []string{mediatype.Voice}, PageRequest{Page: 1, PageSize: 20})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 1 || len(page.Items) != 1 || page.Items[0].MediaID != 990604 {
		t.Fatalf("只看音声应有这 1 条, 实际 total=%d items=%d", page.Total, len(page.Items))
	}
	if info := page.Items[0].MediaInfo; info == nil || info.MediaType != mediatype.Voice || info.Meta.Author != "小烟" || info.Meta.DurationSeconds != 1834 {
		t.Fatalf("音声收藏应补全卡片字段, 实际 %+v", page.Items[0].MediaInfo)
	}
	if all, err := svc.List(ctx, user, nil, PageRequest{Page: 1, PageSize: 20}); err != nil || all.Total != 2 {
		t.Fatalf("对照: 不过滤时应有 2 条 (音声 + 动漫), 实际 %+v err=%v", all, err)
	}

	if r, err := svc.Remove(ctx, user, mediatype.Voice, 990604); err != nil || r.IsFavorited || r.Unchanged {
		t.Fatalf("取消收藏应删掉这一行, 实际 %+v err=%v", r, err)
	}
	if page, err := svc.List(ctx, user, []string{mediatype.Voice}, PageRequest{Page: 1, PageSize: 20}); err != nil || page.Total != 0 {
		t.Fatalf("取消后音声收藏应为空, 实际 %+v err=%v", page, err)
	}
	if page, err := svc.List(ctx, user, []string{mediatype.Anime}, PageRequest{Page: 1, PageSize: 20}); err != nil || page.Total != 1 {
		t.Fatalf("对照: 动漫收藏不受影响, 实际 %+v err=%v", page, err)
	}
}

// ⭐ 「没收藏」必须是真的查过: 没查成时返回错误, ⛔ 不答「没收藏」(那会让收藏按钮显示成未收藏)。
func Test收藏态_没查成不答没收藏(t *testing.T) {
	db := testdb.Open(t)
	repo := NewRepository(db)
	user := newFavoriteTestUser(t, db)
	ctx := context.Background()

	if ok, err := repo.ExistsByUserAndMedia(ctx, user, "anime", 1); err != nil || ok {
		t.Fatalf("没收藏过: 应为 false 且无错误, 实际 %v %v", ok, err)
	}
	if err := repo.Insert(ctx, &Favorite{UserID: user, MediaType: "anime", MediaID: 1}); err != nil {
		t.Fatal(err)
	}
	if ok, err := repo.ExistsByUserAndMedia(ctx, user, "anime", 1); err != nil || !ok {
		t.Fatalf("收藏了: 应为 true, 实际 %v %v", ok, err)
	}
	gone, cancel := context.WithCancel(ctx)
	cancel()
	if ok, err := repo.ExistsByUserAndMedia(gone, user, "anime", 1); err == nil || ok {
		t.Fatalf("没查成: 应返回错误, 实际 %v %v", ok, err)
	}
}
