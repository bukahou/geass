package voice

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"testing"

	"connectrpc.com/connect"

	voicev1 "github.com/bukahou/geass/gen/media/voice/v1"
)

// fakeShuffleRepo 随机播放用到的两个方法: 全部各集的窄行 (已按 出品方, 系列名, 集号 排好) 与按 id 取卡片。
type fakeShuffleRepo struct {
	Repository
	eps []SeriesEpisode
}

func (f *fakeShuffleRepo) ListEpisodes(context.Context) ([]SeriesEpisode, error) {
	return append([]SeriesEpisode(nil), f.eps...), nil
}

func (f *fakeShuffleRepo) ListByIDs(_ context.Context, ids []int64) ([]*Voice, error) {
	var out []*Voice
	for _, e := range f.eps {
		if slices.Contains(ids, e.ID) {
			out = append(out, &Voice{ID: e.ID, Series: e.Series, VoiceType: e.VoiceType})
		}
	}
	// 故意倒过来给: 仓储按 id 取回的顺序不保证, 播放顺序必须由 service 排
	slices.Reverse(out)
	return out, nil
}

// shuffleLibrary 一个小库: 音声 4 个系列 (含没有集号的两集、混了一集喊麦的系列) + 4 篇单篇; 喊麦 2 个系列 + 3 篇单篇。
// 顺序同 ListEpisodes 的 SQL: (出品方, 系列名, 集号正序且没有集号的排最后, id)。
func shuffleLibrary() []SeriesEpisode {
	ep := func(id int64, studio, series string, no int32, typ string) SeriesEpisode {
		return SeriesEpisode{ID: id, Studio: studio, Series: series, EpisodeNo: no, VoiceType: typ, CreatedUnix: 1000 + id}
	}
	return []SeriesEpisode{
		// 单篇 (没有系列名)
		ep(1, "", "", 0, "audio_drama"), ep(2, "", "", 0, "audio_drama"), ep(3, "", "", 0, "hanmai"), ep(4, "", "", 0, "hanmai"),
		// 只有一集的系列 = 单篇
		ep(5, "", "教师妈妈", 2, "hanmai"),
		// 喊麦系列: 12 集里两集没有集号 (排最后)
		ep(10, "", "性感妈妈", 2, "hanmai"), ep(11, "", "性感妈妈", 3, "hanmai"), ep(12, "", "性感妈妈", 4, "hanmai"),
		ep(13, "", "性感妈妈", 0, "hanmai"), ep(14, "", "性感妈妈", 0, "hanmai"),
		ep(20, "", "乱伦一家", 1, "hanmai"), ep(21, "", "乱伦一家", 2, "hanmai"),
		// 同名不同出品方是两个系列
		ep(30, "步非烟", "教师妈妈", 1, "audio_drama"), ep(31, "步非烟", "教师妈妈", 2, "audio_drama"),
		ep(40, "步非烟", "舅妈", 1, "audio_drama"), ep(41, "步非烟", "舅妈", 2, "audio_drama"), ep(42, "步非烟", "舅妈", 3, "audio_drama"),
		// 第一集是音声、第二集被标成喊麦: 整个系列算音声 (类型看第一集)
		ep(50, "小苮儿", "混合", 1, "audio_drama"), ep(51, "小苮儿", "混合", 2, "hanmai"),
		ep(60, "小苮儿", "只一集", 1, "audio_drama"),
		ep(70, "小苮儿", "长篇", 1, "audio_drama"), ep(71, "小苮儿", "长篇", 2, "audio_drama"),
		ep(72, "小苮儿", "长篇", 3, "audio_drama"), ep(73, "小苮儿", "长篇", 4, "audio_drama"),
		ep(80, "", "", 0, "audio_drama"),
	}
}

func strp(s string) *string { return &s }

// playRound 从第一页翻到这一轮结束, 返回全部 id (播放顺序) 与这一轮的 seed。
func playRound(t *testing.T, svc *service, voiceType string, seed *string, limit int) ([]int64, string) {
	t.Helper()
	var (
		out    []int64
		cursor string
		got    string
	)
	for pages := 0; ; pages++ {
		if pages > 100 {
			t.Fatal("翻页停不下来")
		}
		p, err := svc.Shuffle(context.Background(), ShuffleQuery{VoiceType: voiceType, Seed: seed, Cursor: cursor, Limit: limit})
		if err != nil {
			t.Fatal(err)
		}
		if got != "" && p.Seed != got {
			t.Fatalf("同一轮里 seed 变了: %q → %q", got, p.Seed)
		}
		got = p.Seed
		if len(p.Items) > limit {
			t.Fatalf("一页 %d 集, 超过 limit %d", len(p.Items), limit)
		}
		for _, v := range p.Items {
			out = append(out, v.ID)
		}
		if p.NextCursor == "" {
			return out, got
		}
		if len(p.Items) == 0 {
			t.Fatal("有下一页却给了空页")
		}
		cursor = p.NextCursor
	}
}

// 同一 seed: 不论每页几集, 翻完的顺序都一样; 一轮里每集恰好一次。
func Test随机播放_同一seed翻页稳定且不重不漏(t *testing.T) {
	svc := &service{repo: &fakeShuffleRepo{eps: shuffleLibrary()}}
	whole, seed := playRound(t, svc, "audio_drama", strp("固定的种子"), 100)
	if seed != "固定的种子" {
		t.Fatalf("响应的 seed 应是传入的, 实际 %q", seed)
	}
	want := []int64{1, 2, 30, 31, 40, 41, 42, 50, 51, 60, 70, 71, 72, 73, 80}
	sorted := slices.Clone(whole)
	slices.Sort(sorted)
	if !reflect.DeepEqual(sorted, want) {
		t.Fatalf("一轮应恰好放完音声的全部各集 (含混了一集喊麦的系列, 不含喊麦)\ngot  %v\nwant %v", sorted, want)
	}
	for _, limit := range []int{1, 2, 3, 4, 7} {
		if got, _ := playRound(t, svc, "audio_drama", strp("固定的种子"), limit); !reflect.DeepEqual(got, whole) {
			t.Errorf("limit=%d 翻出来的顺序与一次取完不同\ngot  %v\nwant %v", limit, got, whole)
		}
	}
}

// 不同 seed 顺序不同 (单位是作品: 音声这一类有 8 个作品, 两个 seed 排成一样的概率是 1/8!)。
func Test随机播放_不同seed顺序不同(t *testing.T) {
	svc := &service{repo: &fakeShuffleRepo{eps: shuffleLibrary()}}
	a, _ := playRound(t, svc, "audio_drama", strp("a"), 100)
	b, _ := playRound(t, svc, "audio_drama", strp("b"), 100)
	if reflect.DeepEqual(a, b) {
		t.Fatalf("两个 seed 的顺序相同: %v", a)
	}
}

// 系列整部连放, 集的顺序同详情 (输入顺序: 集号正序, 没有集号的最后); 喊麦与音声不混。
func Test随机播放_系列连续且集号有序并按类型隔离(t *testing.T) {
	svc := &service{repo: &fakeShuffleRepo{eps: shuffleLibrary()}}
	wantSeries := map[string][][]int64{
		"audio_drama": {{30, 31}, {40, 41, 42}, {50, 51}, {70, 71, 72, 73}},
		"hanmai":      {{10, 11, 12, 13, 14}, {20, 21}},
	}
	wantAll := map[string][]int64{
		"audio_drama": {1, 2, 30, 31, 40, 41, 42, 50, 51, 60, 70, 71, 72, 73, 80},
		"hanmai":      {3, 4, 5, 10, 11, 12, 13, 14, 20, 21},
	}
	for typ, groups := range wantSeries {
		for _, seed := range []string{"x", "y", "z"} {
			got, _ := playRound(t, svc, typ, strp(seed), 4)
			for _, g := range groups {
				i := slices.Index(got, g[0])
				if i < 0 || i+len(g) > len(got) || !slices.Equal(got[i:i+len(g)], g) {
					t.Errorf("%s seed=%s: 系列 %v 应连着、按集号放完, 实际顺序 %v", typ, seed, g, got)
				}
			}
			sorted := slices.Clone(got)
			slices.Sort(sorted)
			if !slices.Equal(sorted, wantAll[typ]) {
				t.Errorf("%s seed=%s: 应只有这一类的作品\ngot  %v\nwant %v", typ, seed, sorted, wantAll[typ])
			}
		}
	}
}

// 作品集合固定在第一页: 之后新入库的 (新的单篇、已有系列的新一集、id 不单调但入库更晚的) 不进入本轮。
func Test随机播放_作品集合固定在第一页(t *testing.T) {
	repo := &fakeShuffleRepo{eps: shuffleLibrary()}
	svc := &service{repo: repo}
	before, _ := playRound(t, svc, "audio_drama", strp("s"), 100)

	first, err := svc.Shuffle(context.Background(), ShuffleQuery{VoiceType: "audio_drama", Seed: strp("s"), Limit: 2})
	if err != nil {
		t.Fatal(err)
	}
	maxCreated := int64(0)
	for _, e := range repo.eps {
		maxCreated = max(maxCreated, e.CreatedUnix)
	}
	repo.eps = append(repo.eps,
		SeriesEpisode{ID: 90, VoiceType: "audio_drama", CreatedUnix: maxCreated + 10},                                            // 新单篇
		SeriesEpisode{ID: 91, Studio: "步非烟", Series: "舅妈", EpisodeNo: 4, VoiceType: "audio_drama", CreatedUnix: maxCreated + 20}, // 已有系列的新一集
		SeriesEpisode{ID: 9, VoiceType: "audio_drama", CreatedUnix: maxCreated + 30},                                             // id 比快照小, 但入库更晚
	)
	got := []int64{}
	for _, v := range first.Items {
		got = append(got, v.ID)
	}
	cursor := first.NextCursor
	for cursor != "" {
		p, err := svc.Shuffle(context.Background(), ShuffleQuery{VoiceType: "audio_drama", Cursor: cursor, Limit: 2})
		if err != nil {
			t.Fatal(err)
		}
		for _, v := range p.Items {
			got = append(got, v.ID)
		}
		cursor = p.NextCursor
	}
	if !slices.Equal(got, before) {
		t.Fatalf("翻页途中新入库的不该进入本轮\ngot  %v\nwant %v", got, before)
	}
	// 阳性对照: 新的一轮 (不带 cursor) 就有它们了
	next, _ := playRound(t, svc, "audio_drama", strp("s"), 100)
	for _, id := range []int64{9, 90, 91} {
		if !slices.Contains(next, id) {
			t.Errorf("新的一轮应包含 %d, 实际 %v", id, next)
		}
	}
}

// 第一页不传 seed: 服务端生成并给回; 拿它第一页重放得到同样的顺序。
func Test随机播放_服务端生成seed且可重放(t *testing.T) {
	svc := &service{repo: &fakeShuffleRepo{eps: shuffleLibrary()}}
	a, seedA := playRound(t, svc, "hanmai", nil, 3)
	_, seedB := playRound(t, svc, "hanmai", nil, 3)
	if seedA == "" || seedA == seedB {
		t.Fatalf("服务端应每轮生成新的 seed, 实际 %q / %q", seedA, seedB)
	}
	if again, _ := playRound(t, svc, "hanmai", &seedA, 5); !slices.Equal(again, a) {
		t.Fatalf("带回同一个 seed 应得到同样的顺序\ngot  %v\nwant %v", again, a)
	}
}

// 守门: 类型必填; seed 空串 / 超长; 游标是另一类的或 seed 与游标不一致 → InvalidArgument (不查库)。
// 坏游标 (解不开) 按没带处理: 从头开始新的一轮 (与其它端点一致)。
func Test随机播放_参数守门(t *testing.T) {
	repo := &fakeShuffleRepo{eps: shuffleLibrary()}
	svc := &service{repo: repo}
	first, err := svc.Shuffle(context.Background(), ShuffleQuery{VoiceType: "hanmai", Seed: strp("s"), Limit: 2})
	if err != nil || first.NextCursor == "" {
		t.Fatalf("第一页应成功且有下一页, 实际 %+v %v", first, err)
	}
	long := fmt.Sprintf("%065d", 0)
	for name, q := range map[string]ShuffleQuery{
		"类型为空":       {},
		"seed 空串":    {VoiceType: "hanmai", Seed: strp("")},
		"seed 超长":    {VoiceType: "hanmai", Seed: &long},
		"游标是另一类的":    {VoiceType: "audio_drama", Cursor: first.NextCursor},
		"seed 与游标不同": {VoiceType: "hanmai", Seed: strp("t"), Cursor: first.NextCursor},
	} {
		if _, err := svc.Shuffle(context.Background(), q); !errors.Is(err, ErrInvalidShuffle) {
			t.Errorf("%s: 应 ErrInvalidShuffle, 实际 %v", name, err)
		}
	}
	// 同一个 seed 与游标一起带: 照常翻页
	if _, err := svc.Shuffle(context.Background(), ShuffleQuery{VoiceType: "hanmai", Seed: strp("s"), Cursor: first.NextCursor, Limit: 2}); err != nil {
		t.Fatalf("seed 与游标一致时应照常翻页, 实际 %v", err)
	}
	restart, err := svc.Shuffle(context.Background(), ShuffleQuery{VoiceType: "hanmai", Seed: strp("s"), Cursor: "不是游标", Limit: 2})
	if err != nil || !reflect.DeepEqual(restart.Items, first.Items) {
		t.Fatalf("坏游标应按没带处理 (与第一页相同), 实际 %+v %v", restart, err)
	}
	// 不存在的类型: 空页, 没有下一页 (与列表的类型过滤同一约定: 不校验取值)
	if p, err := svc.Shuffle(context.Background(), ShuffleQuery{VoiceType: "nope"}); err != nil || len(p.Items) != 0 || p.NextCursor != "" {
		t.Fatalf("不存在的类型应是空页, 实际 %+v %v", p, err)
	}
	// RPC 层: InvalidArgument
	_, err = NewAPI(svc).Shuffle(context.Background(), connect.NewRequest(&voicev1.ShuffleRequest{}))
	if connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("RPC 缺类型应 InvalidArgument, 实际 %v", err)
	}
}

// RPC: 请求字段原样进 service, 响应按播放顺序 + 游标 + seed。
func Test随机播放_RPC(t *testing.T) {
	svc := &service{repo: &fakeShuffleRepo{eps: shuffleLibrary()}}
	want, _ := playRound(t, svc, "hanmai", strp("k"), 4)
	resp, err := NewAPI(svc).Shuffle(context.Background(), connect.NewRequest(&voicev1.ShuffleRequest{VoiceType: "hanmai", Seed: strp("k"), Limit: 4}))
	if err != nil {
		t.Fatal(err)
	}
	m := resp.Msg
	var got []int64
	for _, v := range m.GetItems() {
		got = append(got, v.GetId())
	}
	if !slices.Equal(got, want[:4]) || m.GetSeed() != "k" || m.GetNextCursor() == "" {
		t.Fatalf("RPC 第一页应是这一轮的前 4 集 + seed + 游标, 实际 %v seed=%q cursor=%q", got, m.GetSeed(), m.GetNextCursor())
	}
}
