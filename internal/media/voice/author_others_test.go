package voice

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"gorm.io/gorm"

	"github.com/bukahou/geass/internal/media/mediatest"
)

// ⭐ 系列内的先后只一份: 集号正序、没有集号的排最后 (MySQL 的 ASC 把 NULL 排最前), 同号 id 正序。
// 全部音声的组内顺序也用它 (阳性对照: 不是另写了一份)。
func Test集号顺序_没有集号的排最后(t *testing.T) {
	if !strings.HasPrefix(episodeOrder, "voice.episode_no IS NULL") {
		t.Fatalf("系列内顺序必须先把没有集号的排到最后: %s", episodeOrder)
	}
	if !strings.HasSuffix(seriesGroupedOrder, episodeOrder) {
		t.Fatalf("全部音声的组内顺序应当就是 episodeOrder: %s", seriesGroupedOrder)
	}
}

// 作品页「其它音声」: 每个名字按「、」整名匹配, 之间 OR 且整体加括号 (否则会吞掉后面的排除条件);
// 不含本集与同系列 (出品方, 系列名) 各集。
func Test其它音声_按拆开的名字任一位匹配并排除本集与同系列(t *testing.T) {
	db, sqls := mediatest.CaptureSQL(t)
	r := &repository{db: db}
	if _, _, err := r.ListByAnyAuthor(context.Background(), []string{"小烟", "小琳"}, 12, SeriesKey{Series: "姐姐妈妈齐沦陷"}, 0, 8); err != nil {
		t.Fatal(err)
	}
	list := mediatest.ListQuery(t, sqls())
	for _, want := range []string{
		"(CONCAT('、', voice.author, '、') LIKE '%、小烟、%' OR CONCAT('、', voice.author, '、') LIKE '%、小琳、%')",
		"voice.id <> 12",
		"(voice.series IS NULL OR voice.series <> '姐姐妈妈齐沦陷' OR COALESCE(voice.studio, '') <> '')",
	} {
		if !strings.Contains(list, want) {
			t.Fatalf("SQL 缺 %q:\n%s", want, list)
		}
	}
}

// 没有系列的单篇: 只排除本集 (⛔ 不能把「系列为空」当成一个系列排除掉, 那会连其它单篇一起丢掉); 没有名字 → 永假。
func Test其它音声_单篇只排除本集且没有名字时一部都不算(t *testing.T) {
	db, sqls := mediatest.CaptureSQL(t)
	r := &repository{db: db}
	if _, _, err := r.ListByAnyAuthor(context.Background(), []string{"小烟"}, 25, SeriesKey{}, 0, 8); err != nil {
		t.Fatal(err)
	}
	if list := mediatest.ListQuery(t, sqls()); strings.Contains(list, "voice.series <>") || !strings.Contains(list, "voice.id <> 25") {
		t.Fatalf("单篇应只排除本集:\n%s", list)
	}
	db2, sqls2 := mediatest.CaptureSQL(t)
	r2 := &repository{db: db2}
	if _, _, err := r2.ListByAnyAuthor(context.Background(), nil, 25, SeriesKey{}, 0, 8); err != nil {
		t.Fatal(err)
	}
	if list := mediatest.ListQuery(t, sqls2()); !strings.Contains(list, "1 = 0") {
		t.Fatalf("没有名字时应是永假条件:\n%s", list)
	}
}

// fakeAuthorRepo 只实现「其它音声」用到的两个方法 (嵌入接口占位, 意外调到别的会 nil panic)。
type fakeAuthorRepo struct {
	Repository
	self       *Voice
	gotNames   []string
	gotID      int64
	gotSeries  SeriesKey
	anyAuthors bool
}

func (f *fakeAuthorRepo) GetByID(context.Context, int64) (*Voice, error) {
	if f.self == nil {
		return nil, gorm.ErrRecordNotFound
	}
	return f.self, nil
}

func (f *fakeAuthorRepo) ListByAnyAuthor(_ context.Context, names []string, id int64, series SeriesKey, _, _ int) ([]*Voice, TypeCounts, error) {
	f.anyAuthors, f.gotNames, f.gotID, f.gotSeries = true, names, id, series
	return []*Voice{{ID: 99}}, TypeCounts{"audio_drama": 2, "hanmai": 5}, nil
}

// 作者串按「、」拆开 (与维度统计同一拆法) 后交给仓储; 没有作者 / 没有这一集 → 空页且不查库。
func Test其它音声_服务按作者拆名(t *testing.T) {
	repo := &fakeAuthorRepo{self: &Voice{ID: 51, Studio: "步非烟", Series: "放浪的岳母", Author: "点心、沙拉、 小瑶"}}
	p, err := (&service{repo: repo}).ListAuthorOthers(context.Background(), 51, 1, 8)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(repo.gotNames, "|") != "点心|沙拉|小瑶" || repo.gotID != 51 || repo.gotSeries != (SeriesKey{Studio: "步非烟", Series: "放浪的岳母"}) || p.Total != 7 {
		t.Fatalf("应按拆开的三个名字、排除本集与系列 (出品方, 系列名) 查, 实际 names=%v id=%d series=%+v total=%d", repo.gotNames, repo.gotID, repo.gotSeries, p.Total)
	}
	// 总数 = 按类型拆开的各项之和, 拆开的件数原样带出 (契约: 段之和 = total)
	if !reflect.DeepEqual(p.TotalCounts, TypeCounts{"audio_drama": 2, "hanmai": 5}) {
		t.Fatalf("按类型拆开的总数应原样带出, 实际 %v", p.TotalCounts)
	}
	for _, self := range []*Voice{nil, {ID: 3}} {
		repo := &fakeAuthorRepo{self: self}
		p, err := (&service{repo: repo}).ListAuthorOthers(context.Background(), 3, 1, 8)
		if err != nil || repo.anyAuthors || p.Total != 0 || len(p.Items) != 0 {
			t.Fatalf("没有这一集或没有作者应是空页且不查库, 实际 %+v %v queried=%v", p, err, repo.anyAuthors)
		}
	}
}
