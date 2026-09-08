package diary

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/bukahou/geass/internal/mediaclient"
	"github.com/bukahou/geass/pkg/binuuid"
)

// fakeRepo 记录收到的参数, 用来证明"租户条件确实传下去了"。
type fakeRepo struct {
	inserted   *Diary
	updated    map[string]any
	lastUser   binuuid.ID
	lastID     int64
	rows       int64
	item       *Diary
	listFrom   string
	listTo     string
	listOffset int
	listLimit  int
}

func (f *fakeRepo) ListByUser(_ context.Context, u binuuid.ID, from, to string, off, lim int) ([]*Diary, int64, error) {
	f.lastUser, f.listFrom, f.listTo, f.listOffset, f.listLimit = u, from, to, off, lim
	if f.item == nil {
		return nil, 0, nil
	}
	return []*Diary{f.item}, 1, nil
}
func (f *fakeRepo) GetByIDAndUser(_ context.Context, u binuuid.ID, id int64) (*Diary, error) {
	f.lastUser, f.lastID = u, id
	return f.item, nil
}
func (f *fakeRepo) Insert(_ context.Context, d *Diary) error { f.inserted = d; return nil }
func (f *fakeRepo) UpdateByIDAndUser(_ context.Context, u binuuid.ID, id int64, fields map[string]any) (int64, error) {
	f.lastUser, f.lastID, f.updated = u, id, fields
	return f.rows, nil
}
func (f *fakeRepo) SoftDeleteByIDAndUser(_ context.Context, u binuuid.ID, id int64) (int64, error) {
	f.lastUser, f.lastID = u, id
	return f.rows, nil
}

func newUser(t *testing.T) binuuid.ID {
	t.Helper()
	id, err := binuuid.New()
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// ⭐ 日记的核心前提: 可以完全不关联作品。
// 这条就是"它不能塞进 history"的那个理由本身 —— 破了它, 整个建模就白做了。
func Test创建_不关联作品也能写(t *testing.T) {
	repo := &fakeRepo{}
	svc := NewDiaryService(repo, nil)
	if _, err := svc.Create(context.Background(), newUser(t), Input{Content: "今天什么都没看"}); err != nil {
		t.Fatalf("无关联作品的日记应能写入, 实际 %v", err)
	}
	if repo.inserted.MediaType != nil || repo.inserted.MediaID != nil {
		t.Fatal("没给作品时不该写入任何作品字段")
	}
}

// ⭐ "今天"由服务端定 (JST), 不由客户端定。
func Test创建_日期缺省用服务端今天(t *testing.T) {
	repo := &fakeRepo{}
	svc := NewDiaryService(repo, nil)
	if _, err := svc.Create(context.Background(), newUser(t), Input{Content: "x"}); err != nil {
		t.Fatal(err)
	}
	want := time.Now().In(jst).Format(dateLayout)
	if repo.inserted.EntryDate != want {
		t.Fatalf("缺省日期应是 JST 的今天 %s, 实际 %s", want, repo.inserted.EntryDate)
	}
	// 对照: 显式给了日期就用给的那个。
	repo2 := &fakeRepo{}
	svc2 := NewDiaryService(repo2, nil)
	if _, err := svc2.Create(context.Background(), newUser(t), Input{Content: "x", EntryDate: "2024-01-02"}); err != nil {
		t.Fatal(err)
	}
	if repo2.inserted.EntryDate != "2024-01-02" {
		t.Fatalf("显式日期应原样使用, 实际 %s", repo2.inserted.EntryDate)
	}
}

// mood: 0 = 没标 → 写 NULL。⛔ 0 不得成为一个合法心情值。
func Test创建_没标心情写NULL(t *testing.T) {
	repo := &fakeRepo{}
	svc := NewDiaryService(repo, nil)
	if _, err := svc.Create(context.Background(), newUser(t), Input{Content: "x"}); err != nil {
		t.Fatal(err)
	}
	if repo.inserted.Mood != nil {
		t.Fatalf("没标心情应写 NULL, 实际 %v", *repo.inserted.Mood)
	}
	// 对照: 标了就要写进去。
	repo2 := &fakeRepo{}
	svc2 := NewDiaryService(repo2, nil)
	if _, err := svc2.Create(context.Background(), newUser(t), Input{Content: "x", Mood: 3}); err != nil {
		t.Fatal(err)
	}
	if repo2.inserted.Mood == nil || *repo2.inserted.Mood != 3 {
		t.Fatalf("标了心情应写入 3, 实际 %v", repo2.inserted.Mood)
	}
}

func Test校验_边界(t *testing.T) {
	svc := NewDiaryService(&fakeRepo{}, nil)
	u := newUser(t)
	cases := []struct {
		name string
		in   Input
		want error
	}{
		{"空正文", Input{Content: "   "}, ErrEmptyContent},
		{"正文超长", Input{Content: strings.Repeat("字", MaxContentLen+1)}, ErrContentTooLong},
		{"心情越界", Input{Content: "x", Mood: 6}, ErrBadMood},
		{"作品类型非法", Input{Content: "x", MediaType: "book", MediaID: 1}, ErrBadMediaType},
		{"只给id没给类型", Input{Content: "x", MediaID: 5}, ErrBadMediaType},
		{"给类型没给id", Input{Content: "x", MediaType: "anime"}, ErrBadMediaType},
		{"日期格式错", Input{Content: "x", EntryDate: "2024/01/02"}, ErrBadDate},
	}
	for _, c := range cases {
		if _, err := svc.Create(context.Background(), u, c.in); !errors.Is(err, c.want) {
			t.Fatalf("%s: 期望 %v, 实际 %v", c.name, c.want, err)
		}
	}
	// 对照: 合法输入必须通过 —— 否则上面全过可能只是因为"什么都不让写"。
	if _, err := svc.Create(context.Background(), u,
		Input{Content: "正常", Mood: 5, MediaType: "anime", MediaID: 1}); err != nil {
		t.Fatalf("对照失败: 合法输入被拒 %v", err)
	}
}

// ⚠️ 正文长度按【字符】算: 中文一个字 3 字节, 按字节算会让中文上限只剩三分之一。
func Test校验_长度按字符不按字节(t *testing.T) {
	svc := NewDiaryService(&fakeRepo{}, nil)
	// 恰好上限的全中文正文 (字节数是上限的 3 倍) 必须通过。
	ok := strings.Repeat("字", MaxContentLen)
	if len(ok) <= MaxContentLen {
		t.Fatalf("对照失败: 用例的字节数 (%d) 没有超过字符上限, 测不出这件事", len(ok))
	}
	if _, err := svc.Create(context.Background(), newUser(t), Input{Content: ok}); err != nil {
		t.Fatalf("恰好 %d 个中文字应通过, 实际 %v", MaxContentLen, err)
	}
}

// ⭐ 全量替换: 不给 media 时显式写 NULL, ⛔ 不是"保持原值"。
func Test更新_全量替换而非保留(t *testing.T) {
	repo := &fakeRepo{rows: 1, item: &Diary{ID: 1, Content: "x", EntryDate: "2024-01-01"}}
	svc := NewDiaryService(repo, nil)
	if _, err := svc.Update(context.Background(), newUser(t), 1, Input{Content: "改过了"}); err != nil {
		t.Fatal(err)
	}
	if v, ok := repo.updated["media_type"]; !ok || v != nil {
		t.Fatalf("不传 media 应显式写 NULL 以解除关联, 实际 %v", repo.updated["media_type"])
	}
	if _, ok := repo.updated["entry_date"]; ok {
		t.Fatal("⛔ 归属日期不可改, 不该出现在更新字段里")
	}
}

// 改不到 (不存在 / 不属于我) 一律 ErrNotFound。
func Test更新与删除_够不着时报NotFound(t *testing.T) {
	repo := &fakeRepo{rows: 0}
	svc := NewDiaryService(repo, nil)
	u := newUser(t)
	if _, err := svc.Update(context.Background(), u, 9, Input{Content: "x"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("期望 ErrNotFound, 实际 %v", err)
	}
	if err := svc.Delete(context.Background(), u, 9); !errors.Is(err, ErrNotFound) {
		t.Fatalf("期望 ErrNotFound, 实际 %v", err)
	}
	// ⭐ 租户条件确实传到了 repository —— 这是"改不到别人日记"的实际保证。
	if repo.lastUser != u {
		t.Fatal("repository 应收到调用者的 user_id")
	}
}

// enrich 失败时日记正文照常返回 —— 它是用户自己写的内容,
// 不该因为 media 服务不可用而看不见。
func Test读取_关联作品取不到也照常返回(t *testing.T) {
	mt, mid := "anime", int64(7)
	repo := &fakeRepo{item: &Diary{ID: 1, Content: "正文", MediaType: &mt, MediaID: &mid}}
	svc := NewDiaryService(repo, failingMedia{})
	e, err := svc.Get(context.Background(), newUser(t), 1)
	if err != nil {
		t.Fatalf("media 不可用时日记仍应可读, 实际 %v", err)
	}
	if e.Content != "正文" {
		t.Fatalf("正文丢了: %q", e.Content)
	}
	if e.MediaInfo != nil {
		t.Fatal("取不到作品信息时不该编一个出来")
	}
}

type failingMedia struct{}

func (failingMedia) BatchGetByType(context.Context, string, []int64) (map[int64]*mediaclient.MediaInfo, error) {
	return nil, errors.New("media 挂了")
}

func Test分页_边界被钉住(t *testing.T) {
	repo := &fakeRepo{}
	svc := NewDiaryService(repo, nil)
	u := newUser(t)
	// 非法页码退化成第一页, 而不是负 offset (负 offset 在 MySQL 上是语法错误)。
	if _, _, err := svc.List(context.Background(), u, "", "", 0, 0); err != nil {
		t.Fatal(err)
	}
	if repo.listOffset != 0 || repo.listLimit != 20 {
		t.Fatalf("page=0/size=0 应退化成 offset=0/limit=20, 实际 %d/%d", repo.listOffset, repo.listLimit)
	}
	// 上限封顶: 一个没有上限的 pageSize 是"一次请求拉走整张表"的入口。
	if _, _, err := svc.List(context.Background(), u, "", "", 1, 100000); err != nil {
		t.Fatal(err)
	}
	if repo.listLimit != 100 {
		t.Fatalf("pageSize 应封顶到 100, 实际 %d", repo.listLimit)
	}
}
