package library

import (
	"context"
	"slices"
	"testing"

	historyv1 "github.com/bukahou/geass/gen/history/v1"
	libraryv1 "github.com/bukahou/geass/gen/library/v1"
)

// 列表翻到一半时有集入库、有集删掉: 每一种顺序都不漏、不重。
//
// 1–6 (与后来的 10) 在每一种顺序下都并列 —— 同一刻入库、同样长、同分、同一刻听过, 只能靠 id 分先后;
// 每页 4 集, 第一页正好断在它们中间。7、8 在它们前面, 9 (与后来的 12) 在它们后面。

const (
	aheadOfTies = iota
	amongTies
	behindTies
)

func (f *fakeVoiceSources) add(id int64, place int) {
	e := VoiceEntry{ID: id, DurationSec: 600, CreatedUnix: 100}
	stars, minutesAgo := int32(4), 5
	switch place {
	case aheadOfTies:
		e.DurationSec, e.CreatedUnix, stars, minutesAgo = 300, 200, 5, 1
	case behindTies:
		e.DurationSec, e.CreatedUnix, stars, minutesAgo = 900, 50, 3, 9
	}
	f.entries = append(f.entries, e)
	f.progress = append(f.progress, played(id, true, minutesAgo))
	f.marks.Stars[id] = stars
}

func (f *fakeVoiceSources) remove(id int64) {
	f.entries = slices.DeleteFunc(f.entries, func(e VoiceEntry) bool { return e.ID == id })
	f.progress = slices.DeleteFunc(f.progress, func(p VoiceProgress) bool { return p.MediaID == id })
	delete(f.marks.Stars, id)
}

func tiedVoices() *fakeVoiceSources {
	f := &fakeVoiceSources{marks: VoiceMarks{Stars: map[int64]int32{}, NotRecommendedStars: favoriteNotRecommended()}}
	for _, id := range []int64{1, 3, 4, 5, 6} { // 2 留给翻页途中入库
		f.add(id, amongTies)
	}
	f.add(7, aheadOfTies)
	f.add(8, aheadOfTies)
	f.add(9, behindTies)
	return f
}

func voicePage(t *testing.T, svc *VoiceQueryService, order libraryv1.VoiceOrder, cursor string) (ids []int64, next string) {
	t.Helper()
	resp, err := svc.QueryVoices(context.Background(), &libraryv1.QueryVoicesRequest{Filter: adFilter(), Order: order, Cursor: cursor, Limit: 4})
	if err != nil {
		t.Fatalf("%s: %v", order, err)
	}
	for _, it := range resp.GetItems() {
		ids = append(ids, it.GetMediaId())
	}
	return ids, resp.GetNextCursor()
}

func TestQueryVoices_翻页途中增删_每种顺序都不漏不重(t *testing.T) {
	if len(voiceOrders) != len(libraryv1.VoiceOrder_name)-1 {
		t.Fatalf("应覆盖契约里的全部顺序, 可选的只有 %v", voiceOrders)
	}
	for _, order := range voiceOrders {
		t.Run(order.String(), func(t *testing.T) {
			src := tiedVoices()
			svc := NewVoiceQueryService(src.sources())
			first, cursor := voicePage(t, svc, order, "")
			random := order == libraryv1.VoiceOrder_VOICE_ORDER_RANDOM
			if !random && !slices.Equal(first, []int64{8, 7, 6, 5}) {
				t.Fatalf("第一页应是 8 7 6 5, 实际 %v", first)
			}

			// 看过的删两集 (其中一集是这一页的最后一集, 下一页正是从它后面接), 没看到的删一集
			unseen := int64(3)
			if random {
				unseen = slices.DeleteFunc([]int64{1, 3, 4, 5, 6, 7, 8, 9}, func(id int64) bool { return slices.Contains(first, id) })[0]
			}
			removed := []int64{first[1], first[3], unseen}
			for _, id := range removed {
				src.remove(id)
			}
			// 入库五集: 一集排在最前, 并列的那一群里位置在前在后各一集, 最后面两集
			src.add(2, amongTies)
			src.add(10, amongTies)
			src.add(11, aheadOfTies)
			src.add(12, behindTies)
			src.add(13, behindTies)

			var rest []int64
			for pages := 0; cursor != ""; pages++ {
				if pages > 5 {
					t.Fatal("翻页没有结束")
				}
				var ids []int64
				ids, cursor = voicePage(t, svc, order, cursor)
				rest = append(rest, ids...)
			}

			// 随机顺序的先后由种子定, 只查「不漏不重」; 别的顺序把整个后半段写死
			if !random && !slices.Equal(rest, []int64{4, 2, 1, 13, 12, 9}) {
				t.Errorf("后面几页应是 4 2 1 13 12 9, 实际 %v", rest)
			}
			seen := map[int64]int{}
			for _, id := range append(slices.Clone(first), rest...) {
				seen[id]++
				if seen[id] > 1 {
					t.Errorf("%d 出现了两次: %v + %v", id, first, rest)
				}
			}
			for _, id := range []int64{1, 3, 4, 5, 6, 7, 8, 9} {
				if seen[id] == 0 && !slices.Contains(removed, id) {
					t.Errorf("%d 一直都在, 却漏掉了: %v + %v", id, first, rest)
				}
			}
			if slices.Contains(rest, unseen) {
				t.Errorf("%d 翻到之前就删掉了, 不该再出现: %v", unseen, rest)
			}
		})
	}
}

// 翻页途中听了一集、改了一集的评分, 这两集换到了已经翻过的位置: 后面不再出现, 其余的一集不少。
func TestQueryVoices_翻页途中听过与改分_其余不漏不重(t *testing.T) {
	for _, order := range []libraryv1.VoiceOrder{libraryv1.VoiceOrder_VOICE_ORDER_MY_RATING_DESC, libraryv1.VoiceOrder_VOICE_ORDER_LAST_PLAYED_DESC} {
		t.Run(order.String(), func(t *testing.T) {
			src := tiedVoices()
			svc := NewVoiceQueryService(src.sources())
			_, cursor := voicePage(t, svc, order, "")
			src.marks.Stars[3] = 5
			for i := range src.progress {
				if src.progress[i].MediaID == 3 {
					src.progress[i] = VoiceProgress{MediaID: 3, Progress: &historyv1.EpisodeProgress{Episode: 1}, PlayedAt: t0}
				}
			}
			rest, next := voicePage(t, svc, order, cursor)
			if !slices.Equal(rest, []int64{4, 1, 9}) || next != "" {
				t.Fatalf("后面应是 4 1 9 (3 排到前面去了), 实际 %v (还有下一页: %v)", rest, next != "")
			}
		})
	}
}
