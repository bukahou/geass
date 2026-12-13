package library

import (
	"context"
	"testing"

	libraryv1 "github.com/bukahou/geass/gen/library/v1"
)

// 「不再推荐」的门槛不在 library: 随机顺序 (列表 total)、入口条「全部」、今天的一批都只看 favorite 给的档位。
// 夹具评分: 1→5、2→2、3→4、4→1、5→3、8→5、10→2 (10 集)。档位换一组, 三处一起变。
func TestNotRecommended_档位来自favorite_不写死(t *testing.T) {
	for _, c := range []struct {
		name     string
		levels   map[int32]bool
		excluded []int64
	}{
		{"现行 (1–2 星)", map[int32]bool{1: true, 2: true}, []int64{2, 4, 10}},
		{"只有 1 星", map[int32]bool{1: true}, []int64{4}},
		{"1–3 星", map[int32]bool{1: true, 2: true, 3: true}, []int64{2, 4, 5, 10}},
		{"没有档位", map[int32]bool{}, nil},
	} {
		f := voiceFixture()
		f.marks.NotRecommendedStars = c.levels
		svc := homeService(f)
		seed := "s"
		ids, total, _ := queryAll(t, svc, &libraryv1.QueryVoicesRequest{Filter: adFilter(), Seed: &seed})
		if want := int64(10 - len(c.excluded)); total != want || len(ids) != int(want) {
			t.Errorf("%s: 随机应 %d 集, 实际 total %d / %d 集", c.name, want, total, len(ids))
		}
		for _, id := range c.excluded {
			if containsInt64(ids, id) {
				t.Errorf("%s: 随机里不该有 %d", c.name, id)
			}
		}
		home, err := svc.GetVoiceHome(context.Background(), "u1", &libraryv1.GetVoiceHomeRequest{VoiceType: "audio_drama"})
		if err != nil {
			t.Fatal(err)
		}
		if all := home.GetEntries()[0]; all.GetKey() != libraryv1.VoiceHomeEntryKey_VOICE_HOME_ENTRY_KEY_ALL || all.GetCount() != total {
			t.Errorf("%s: 入口条「全部」应 = 随机的 total %d, 实际 %v", c.name, total, all)
		}
		for b := int32(0); b < 4; b++ {
			h, err := svc.GetVoiceHome(context.Background(), "u1", &libraryv1.GetVoiceHomeRequest{VoiceType: "audio_drama", Batch: b})
			if err != nil {
				t.Fatal(err)
			}
			for _, it := range h.GetToday().GetItems() {
				if containsInt64(c.excluded, it.GetItem().GetMediaId()) {
					t.Errorf("%s: 第 %d 批出了不再推荐的 %d", c.name, b, it.GetItem().GetMediaId())
				}
			}
		}
	}
}

// 标签格: 这个库至少一半的集挂了标签才出 (边界含 50%); 一集都没有时不出。
func TestLibraryShowsTags_至少一半(t *testing.T) {
	rows := func(tagged, total int) []voiceRow {
		out := make([]voiceRow, total)
		for i := 0; i < tagged; i++ {
			out[i].TagIDs = []int64{1}
		}
		return out
	}
	for _, c := range []struct {
		tagged, total int
		want          bool
	}{
		{0, 0, false}, {1, 2, true}, {50, 100, true}, {49, 100, false}, {73, 100, true}, {2, 279, false}, {279, 279, true},
	} {
		if got := libraryShowsTags(rows(c.tagged, c.total)); got != c.want {
			t.Errorf("%d/%d 挂了标签: 应 %v, 实际 %v", c.tagged, c.total, c.want, got)
		}
	}
}

// 入口条: 挂标签的不到一半的库 (这里的喊麦 1/3) 整格不出, 其余格照旧; 音声 (7/10) 照出。
func TestGetVoiceHome_标签格按数据出(t *testing.T) {
	f := voiceFixture()
	f.entries = append(f.entries, VoiceEntry{ID: 902, DurationSec: 60}, VoiceEntry{ID: 903, DurationSec: 60}) // 喊麦: 901 有标签, 902 / 903 没有
	svc := homeService(f)
	keysOf := func(vt string) []libraryv1.VoiceHomeEntryKey {
		h, err := svc.GetVoiceHome(context.Background(), "u1", &libraryv1.GetVoiceHomeRequest{VoiceType: vt})
		if err != nil {
			t.Fatal(err)
		}
		var keys []libraryv1.VoiceHomeEntryKey
		for _, e := range h.GetEntries() {
			keys = append(keys, e.GetKey())
		}
		return keys
	}
	ad, hm := keysOf("audio_drama"), keysOf("hanmai")
	if len(ad) != len(homeEntryOrder) || ad[len(ad)-1] != libraryv1.VoiceHomeEntryKey_VOICE_HOME_ENTRY_KEY_TAGS {
		t.Fatalf("音声 7/10 挂了标签, 应出全部 7 格 (标签在最后), 实际 %v", ad)
	}
	if len(hm) != len(homeEntryOrder)-1 {
		t.Fatalf("喊麦 1/3 挂了标签, 应少标签那一格, 实际 %v", hm)
	}
	for _, k := range hm {
		if k == libraryv1.VoiceHomeEntryKey_VOICE_HOME_ENTRY_KEY_TAGS {
			t.Fatalf("喊麦不该有标签格, 实际 %v", hm)
		}
	}
}
