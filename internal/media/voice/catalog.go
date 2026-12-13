package voice

import (
	"context"
	"errors"
	"sort"

	"github.com/bukahou/geass/internal/media/shared"
)

// ErrCatalogVoiceType ListCatalog 没给类型 (api 层映射成 InvalidArgument)。
var ErrCatalogVoiceType = errors.New("voice_type 必填 (audio_drama / hanmai)")

// CatalogEntry 组合筛选素材的一集: 匹配用的字段已按本包的规则算好 (作者拆开、成系列判好), 调用方只做集合比较。
type CatalogEntry struct {
	ID          int64
	DurationSec int32
	// CreatedUnix 入库时刻 (Unix 秒); 0 = 库里没有。
	CreatedUnix int64
	// Authors 作者串按「、」拆开 (dimColumns 的作者列, 与 ListByAuthor 同一拆法)。
	Authors []string
	// TagIDs 升序。
	TagIDs []int64
	// InSeries 所在 (出品方, 系列名) 有两集以上 (groupBySeries + isSeries, 各集不论类型 —— 与 singlesOnlyWhere 互补)。
	InSeries bool
}

// CatalogSeries 这一类的一个系列 (selectSeries 按类型挑出的, 与 ListSeries 同一份清单与顺序)。
type CatalogSeries struct {
	Name   string
	Studio string
	// Author 第一集的作者串 (原样)。
	Author string
	// EpisodeIDs 各集 id, 顺序同作品页「同一系列」(episodeOrder); 含别的类型的集。
	EpisodeIDs []int64
}

// Catalog 一类音声的组合筛选素材: 各集 + 系列清单。
type Catalog struct {
	Entries []CatalogEntry
	Series  []CatalogSeries
}

// TagPair voice_tags 的一行。
type TagPair struct {
	VoiceID int64 `gorm:"column:voice_id"`
	TagID   int64 `gorm:"column:tag_id"`
}

// ListCatalog voiceType 这一类的全部各集 (每集按自己的类型, 按 id 正序) 与这一类的系列清单 (类型看第一集)。
//
// 成系列要看同一 (出品方, 系列名) 的【全部】各集 (含别的类型), 所以归组用全表窄行, 归完再按类型挑。
func (s *service) ListCatalog(ctx context.Context, voiceType string) (*Catalog, error) {
	if voiceType == "" {
		return nil, ErrCatalogVoiceType
	}
	eps, err := s.repo.ListEpisodes(ctx)
	if err != nil {
		return nil, err
	}
	pairs, err := s.repo.ListTagPairs(ctx, voiceType)
	if err != nil {
		return nil, err
	}
	return &Catalog{Entries: buildCatalog(eps, pairs, voiceType), Series: buildCatalogSeries(eps, voiceType)}, nil
}

// buildCatalogSeries 纯函数: 全部窄行 (按 listEpisodeRows 的顺序) → 这一类的系列清单。挑法与顺序全在 selectSeries。
func buildCatalogSeries(eps []SeriesEpisode, voiceType string) []CatalogSeries {
	groups := selectSeries(eps, SeriesFilter{VoiceType: voiceType})
	out := make([]CatalogSeries, 0, len(groups))
	for _, g := range groups {
		ids := make([]int64, 0, len(g.eps))
		for _, e := range g.eps {
			ids = append(ids, e.ID)
		}
		out = append(out, CatalogSeries{Name: g.key.Series, Studio: g.key.Studio, Author: g.first().Author, EpisodeIDs: ids})
	}
	return out
}

// buildCatalog 纯函数: 全部窄行 + 这一类的标签行 → 这一类的素材 (按 id 正序)。
func buildCatalog(eps []SeriesEpisode, pairs []TagPair, voiceType string) []CatalogEntry {
	inSeries := map[int64]bool{}
	for _, g := range groupBySeries(eps) {
		if !g.isSeries() {
			continue
		}
		for _, e := range g.eps {
			inSeries[e.ID] = true
		}
	}
	tags := map[int64][]int64{}
	for _, p := range pairs {
		tags[p.VoiceID] = append(tags[p.VoiceID], p.TagID)
	}
	authorCol := dimColumns[shared.DimAuthor]
	out := make([]CatalogEntry, 0, len(eps))
	for _, e := range eps {
		if e.VoiceType != voiceType {
			continue
		}
		ts := tags[e.ID]
		sort.Slice(ts, func(i, j int) bool { return ts[i] < ts[j] })
		out = append(out, CatalogEntry{
			ID: e.ID, DurationSec: e.DurationSec, CreatedUnix: e.CreatedUnix,
			Authors: authorCol.Values(e.Author), TagIDs: ts, InSeries: inSeries[e.ID],
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}
