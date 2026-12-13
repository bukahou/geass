package voice

import (
	"context"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"gorm.io/gorm"

	"github.com/bukahou/geass/internal/media/shared"
	"github.com/bukahou/geass/internal/testdb"
)

// 落库测试: 条件拼在 SQL 里 (作者拆名匹配、题材子查询、类型 / 出品方 / 单篇门槛叠在一起) 对不对, 只有真库判得了。
// 测试库由 scripts/ci_test_schema.sh 按 schema.sql 建; 没有 GEASS_TEST_DB_DSN 时本地跳过, CI 必跑。

// voiceRow 一行测试数据。空串 / 0 落库为 NULL (与线上数据同形: 单篇没有系列名与集号, 没有出品方 / 季)。
type voiceRow struct {
	id      int64
	studio  string
	season  int
	series  string
	ep      int
	author  string
	typ     string
	created string // datetime; 空 = 2026-01-01 00:00:00
	tags    []int64
}

func nullIfZero[T comparable](v T) any {
	var zero T
	if v == zero {
		return nil
	}
	return v
}

// openVoiceDB 连测试库并清空 voice / voice_tags。⛔ 库名不含 test 时拒绝 (清表是破坏性的)。
func openVoiceDB(t *testing.T) *gorm.DB {
	t.Helper()
	db := testdb.Open(t)
	var name string
	if err := db.Raw("SELECT DATABASE()").Scan(&name).Error; err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(name, "test") {
		t.Fatalf("库名 %q 不像测试库, 拒绝清表", name)
	}
	for _, table := range []string{"voice_tags", "voice"} {
		if err := db.Exec("DELETE FROM " + table).Error; err != nil {
			t.Fatalf("清空 %s 失败 (测试库没按 schema.sql 建表?): %v", table, err)
		}
	}
	t.Cleanup(func() {
		db.Exec("DELETE FROM voice_tags")
		db.Exec("DELETE FROM voice")
	})
	return db
}

func insertVoices(t *testing.T, db *gorm.DB, rows ...voiceRow) {
	t.Helper()
	for _, r := range rows {
		created := r.created
		if created == "" {
			created = "2026-01-01 00:00:00"
		}
		typ := r.typ
		if typ == "" {
			typ = "audio_drama"
		}
		err := db.Table("voice").Create(map[string]any{
			"id": r.id, "title": "t", "studio": nullIfZero(r.studio), "season": nullIfZero(r.season),
			"series": nullIfZero(r.series), "episode_no": nullIfZero(r.ep), "author": nullIfZero(r.author),
			"voice_type": typ, "source_md5": fmt.Sprintf("%032d", r.id), "audio_fingerprint": "",
			"media_folder": fmt.Sprintf("/voice/t%06d/", r.id), "duration_sec": 60, "created_at": created,
		}).Error
		if err != nil {
			t.Fatalf("插入 %d 失败: %v", r.id, err)
		}
		for _, tag := range r.tags {
			if err := db.Exec("INSERT INTO voice_tags (voice_id, tag_id) VALUES (?, ?)", r.id, tag).Error; err != nil {
				t.Fatal(err)
			}
		}
	}
}

// filterFixture 作者与喊麦混合: 千媚多数作品是喊麦, 也有两集音声; 「小烟儿」是另一个人。
var filterFixture = []voiceRow{
	{id: 101, series: "性感妈妈", ep: 1, author: "千媚", typ: "hanmai"},
	{id: 102, series: "性感妈妈", ep: 2, author: "千媚", typ: "hanmai"},
	{id: 103, author: "千媚", typ: "hanmai"},
	{id: 104, studio: "步非烟", season: 2, author: "千媚、小烟", tags: []int64{7}},
	{id: 105, studio: "步非烟", season: 2, series: "舅妈", ep: 1, author: "千媚", tags: []int64{7, 8}},
	{id: 106, studio: "步非烟", season: 2, series: "舅妈", ep: 2, author: "小烟", tags: []int64{7}},
	{id: 107, author: "小烟儿", tags: []int64{7, 8}},
	{id: 108, series: "教师妈妈", ep: 2, author: "千媚", typ: "hanmai"}, // 只有一集的系列 = 单篇
}

func pageIDs(t *testing.T, p *Page, err error) []int64 {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	ids := make([]int64, 0, len(p.Items))
	for _, v := range p.Items {
		ids = append(ids, v.ID)
	}
	slices.Sort(ids)
	if int64(len(ids)) != p.Total {
		t.Fatalf("本页 %d 条与总数 %d 不符 (页太小或计数与取数条件不一致)", len(ids), p.Total)
	}
	return ids
}

func TestDB_全部音声_作者题材与其它筛选组合(t *testing.T) {
	db := openVoiceDB(t)
	insertVoices(t, db, filterFixture...)
	svc := NewService(NewRepository(db), shared.NewURLBuilder("https://cdn.example.invalid"))
	ctx := context.Background()
	for _, c := range []struct {
		name string
		f    ListFilter
		want []int64
	}{
		{"不筛 (阳性对照)", ListFilter{}, []int64{101, 102, 103, 104, 105, 106, 107, 108}},
		{"作者", ListFilter{Author: "千媚"}, []int64{101, 102, 103, 104, 105, 108}},
		{"作者+喊麦", ListFilter{Author: "千媚", VoiceType: "hanmai"}, []int64{101, 102, 103, 108}},
		{"作者+音声", ListFilter{Author: "千媚", VoiceType: "audio_drama"}, []int64{104, 105}},
		{"作者+喊麦+单篇", ListFilter{Author: "千媚", VoiceType: "hanmai", SinglesOnly: true}, []int64{103, 108}},
		{"整名匹配", ListFilter{Author: "小烟"}, []int64{104, 106}},
		{"题材 AND", ListFilter{TagIDs: []int64{7, 8}}, []int64{105, 107}},
		{"题材+作者", ListFilter{TagIDs: []int64{7}, Author: "千媚"}, []int64{104, 105}},
		{"题材+作者无交集", ListFilter{TagIDs: []int64{7, 8}, Author: "小烟"}, []int64{}},
		{"作者+出品方+季", ListFilter{Author: "千媚", Scope: Scope{Studio: "步非烟", Season: 2}}, []int64{104, 105}},
		{"作者+没有出品方", ListFilter{Author: "千媚", Scope: Scope{NoStudio: true}}, []int64{101, 102, 103, 108}},
	} {
		p, err := svc.ListByOrder(ctx, OrderByCreatedAt, c.f, 1, 50)
		if got := pageIDs(t, p, err); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: got %v want %v", c.name, got, c.want)
		}
	}
}

// 作者排名按类型计数: 千媚 6 部里 4 部是喊麦; 选喊麦时没有喊麦的作者不出现。
func TestDB_作者排名按类型计数(t *testing.T) {
	db := openVoiceDB(t)
	insertVoices(t, db, filterFixture...)
	svc := NewService(NewRepository(db), shared.NewURLBuilder("https://cdn.example.invalid"))
	counts := func(voiceType string) map[string]int {
		stats, err := svc.ListFacetStats(context.Background(), shared.DimAuthor, "", 0, voiceType, shared.FacetOrderCount)
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]int{}
		for _, s := range stats {
			out[s.Value] = s.Count
		}
		return out
	}
	for _, c := range []struct {
		voiceType string
		want      map[string]int
	}{
		{"", map[string]int{"千媚": 6, "小烟": 2, "小烟儿": 1}},
		{"hanmai", map[string]int{"千媚": 4}},
		{"audio_drama", map[string]int{"千媚": 2, "小烟": 2, "小烟儿": 1}},
		{"不存在的类型", map[string]int{}},
	} {
		if got := counts(c.voiceType); !reflect.DeepEqual(got, c.want) {
			t.Errorf("类型 %q: got %v want %v", c.voiceType, got, c.want)
		}
	}
}

// 系列清单按作者: 系列里任一集含这位就算 (舅妈第二集才有小烟)。
func TestDB_系列清单按作者(t *testing.T) {
	db := openVoiceDB(t)
	insertVoices(t, db, filterFixture...)
	svc := NewService(NewRepository(db), shared.NewURLBuilder("https://cdn.example.invalid"))
	names := func(f SeriesFilter) []string {
		list, err := svc.ListSeries(context.Background(), f)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, x := range list.Items {
			out = append(out, x.Series)
		}
		slices.Sort(out)
		return out
	}
	for _, c := range []struct {
		f    SeriesFilter
		want []string
	}{
		{SeriesFilter{}, []string{"性感妈妈", "舅妈"}},
		{SeriesFilter{Author: "小烟"}, []string{"舅妈"}},
		{SeriesFilter{Author: "千媚"}, []string{"性感妈妈", "舅妈"}},
		{SeriesFilter{Author: "千媚", VoiceType: "hanmai"}, []string{"性感妈妈"}},
	} {
		if got := names(c.f); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%+v: got %v want %v", c.f, got, c.want)
		}
	}
}

// shuffleRound 用真库翻完一轮随机播放。
func shuffleRound(t *testing.T, svc Service, voiceType, seed string, limit int, between func()) []int64 {
	t.Helper()
	var (
		out    []int64
		cursor string
	)
	for pages := 0; pages < 100; pages++ {
		p, err := svc.Shuffle(context.Background(), ShuffleQuery{VoiceType: voiceType, Seed: &seed, Cursor: cursor, Limit: limit})
		if err != nil {
			t.Fatal(err)
		}
		for _, v := range p.Items {
			out = append(out, v.ID)
		}
		if p.NextCursor == "" {
			return out
		}
		if pages == 0 && between != nil {
			between()
		}
		cursor = p.NextCursor
	}
	t.Fatal("翻页停不下来")
	return nil
}

// ⭐ 随机播放的作品口径与列表 / 系列清单是同一个: 一轮放完的各集 = 单篇 (singlesOnly 的 SQL) + 这一类系列的全部各集;
// 系列内顺序与详情的「同一系列」(ListBySeries) 相同; 第一页之后新入库的不进入本轮。
func TestDB_随机播放与列表系列同一口径且集合固定(t *testing.T) {
	db := openVoiceDB(t)
	insertVoices(t, db, filterFixture...)
	insertVoices(t, db,
		voiceRow{id: 201, series: "性感妈妈", author: "千媚", typ: "hanmai"}, // 没有集号: 排在系列最后
		voiceRow{id: 202, studio: "小苮儿", series: "混合", ep: 1, author: "a"},
		voiceRow{id: 203, studio: "小苮儿", series: "混合", ep: 2, author: "a", typ: "hanmai"}, // 类型看第一集: 整部算音声
	)
	svc := NewService(NewRepository(db), shared.NewURLBuilder("https://cdn.example.invalid"))
	ctx := context.Background()
	for _, typ := range []string{"audio_drama", "hanmai"} {
		got := shuffleRound(t, svc, typ, "seed", 3, nil)

		singles, err := svc.ListByOrder(ctx, OrderByCreatedAt, ListFilter{VoiceType: typ, SinglesOnly: true}, 1, 100)
		if err != nil {
			t.Fatal(err)
		}
		want := []int64{}
		for _, v := range singles.Items {
			want = append(want, v.ID)
		}
		list, err := svc.ListSeries(ctx, SeriesFilter{VoiceType: typ})
		if err != nil {
			t.Fatal(err)
		}
		for _, x := range list.Items {
			studio := x.Studio
			eps, err := svc.ListBySeries(ctx, x.Series, &studio, nil, 1, 100)
			if err != nil {
				t.Fatal(err)
			}
			var ids []int64
			for _, v := range eps.Items {
				ids = append(ids, v.ID)
			}
			// 系列整部连着、顺序同详情
			i := slices.Index(got, ids[0])
			if i < 0 || i+len(ids) > len(got) || !slices.Equal(got[i:i+len(ids)], ids) {
				t.Errorf("%s: 系列 %s 应按详情的顺序 %v 连放, 实际 %v", typ, x.Series, ids, got)
			}
			want = append(want, ids...)
		}
		slices.Sort(want)
		sorted := slices.Clone(got)
		slices.Sort(sorted)
		if !slices.Equal(sorted, want) {
			t.Errorf("%s: 一轮应 = 单篇 + 系列各集\ngot  %v\nwant %v", typ, sorted, want)
		}
	}

	// 集合固定: 第一页之后插入新单篇、已有系列的新一集、id 更小但入库更晚的一篇, 本轮都不出现
	before := shuffleRound(t, svc, "hanmai", "fixed", 2, nil)
	got := shuffleRound(t, svc, "hanmai", "fixed", 2, func() {
		insertVoices(t, db,
			voiceRow{id: 900, author: "新", typ: "hanmai", created: "2026-12-10 12:00:00"},
			voiceRow{id: 901, series: "性感妈妈", ep: 3, author: "千媚", typ: "hanmai", created: "2026-12-10 12:00:01"},
			voiceRow{id: 150, author: "新", typ: "hanmai", created: "2026-12-10 12:00:02"},
		)
	})
	if !slices.Equal(got, before) {
		t.Fatalf("翻页途中新入库的不该进入本轮\ngot  %v\nwant %v", got, before)
	}
	// 阳性对照: 新的一轮就有了
	after := shuffleRound(t, svc, "hanmai", "fixed", 50, nil)
	for _, id := range []int64{150, 900, 901} {
		if !slices.Contains(after, id) {
			t.Errorf("新的一轮应包含 %d, 实际 %v", id, after)
		}
	}
}
