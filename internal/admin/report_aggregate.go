package admin

import (
	"cmp"
	"slices"
)

// 查询结果 → 页面口径的纯计算: 补齐没人看的日子与钟点、按类型合计、排缺口。

// knownTables 点名的类型里注册表认识的那些 (注册表顺序)。
func knownTables(types []string) []mediaTable {
	var out []mediaTable
	for _, t := range mediaTables {
		if slices.Contains(types, t.Type) {
			out = append(out, t)
		}
	}
	return out
}

func (d WatchDay) total() int64 {
	var sum int64
	for _, sec := range d.ByType {
		sum += sec
	}
	return sum
}

// fillDays 窗口里每天一项 (从旧到新, 没人看的日子也在); 窗口外的行忽略。
func fillDays(w dayWindow, rows []DayTypeSeconds) []WatchDay {
	dates := w.dates()
	out := make([]WatchDay, len(dates))
	index := make(map[string]int, len(dates))
	for i, date := range dates {
		out[i] = WatchDay{Date: date, ByType: map[string]int64{}}
		index[date] = i
	}
	for _, row := range rows {
		if i, ok := index[row.Date]; ok {
			out[i].ByType[row.MediaType] += row.Seconds
		}
	}
	return out
}

// inWindow 只留窗口里的行。
func inWindow(w dayWindow, rows []DayTypeSeconds) []DayTypeSeconds {
	from, to := w.From.Format(dateLayout), w.To.Format(dateLayout)
	var out []DayTypeSeconds
	for _, row := range rows {
		if row.Date >= from && row.Date < to {
			out = append(out, row)
		}
	}
	return out
}

// fillHours 固定 24 项, 没人看的钟点是 0。
func fillHours(rows []HourSeconds) []HourSeconds {
	out := make([]HourSeconds, 24)
	for i := range out {
		out[i].Hour = int32(i)
	}
	for _, row := range rows {
		if row.Hour >= 0 && row.Hour < 24 {
			out[row.Hour].Seconds += row.Seconds
		}
	}
	return out
}

func withWatchedSeconds(library []LibraryTypeRow, watched []DayTypeSeconds) []LibraryType {
	byType := map[string]int64{}
	for _, row := range watched {
		byType[row.MediaType] += row.Seconds
	}
	out := make([]LibraryType, 0, len(library))
	for _, row := range library {
		out = append(out, LibraryType{LibraryTypeRow: row, WatchedSeconds: byType[row.MediaType]})
	}
	return out
}

// metadataGaps 每项资料一条 (固定顺序), 里面只列有缺口的类型, 从多到少; 同数按注册表顺序。
func metadataGaps(library []LibraryTypeRow) []MetadataGap {
	out := make([]MetadataGap, 0, len(metadataFields))
	for _, f := range metadataFields {
		gap := MetadataGap{Field: f}
		for _, row := range library {
			if n := row.Missing[f]; n > 0 {
				gap.Total += n
				gap.ByType = append(gap.ByType, TypeCount{MediaType: row.MediaType, Count: n})
			}
		}
		slices.SortStableFunc(gap.ByType, func(a, b TypeCount) int { return cmp.Compare(b.Count, a.Count) })
		out = append(out, gap)
	}
	return out
}
