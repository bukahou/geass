package admin

import (
	"errors"
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/bukahou/geass/internal/testdb"
)

func mustField(t *testing.T, mediaType, key string) workField {
	t.Helper()
	table, err := lookupMediaTable(mediaType)
	if err != nil {
		t.Fatal(err)
	}
	f, ok := table.field(key)
	if !ok {
		t.Fatalf("%s 没有字段 %s", mediaType, key)
	}
	return f
}

// 每种形式: 收什么、整理成什么、拒绝时怎么说。
func TestWorkField_整理与校验(t *testing.T) {
	long := strings.Repeat("字", 255)
	for _, tc := range []struct {
		mediaType, key, raw, want, refused string
	}{
		{"anime", "title_cn", "  前后空白　", "前后空白", ""},
		{"anime", "title_cn", " 　\t ", "", "中文名不能空着"},
		{"anime", "title_cn", "", "", "中文名不能空着"},
		{"anime", "title_jp", "   ", "", ""},
		{"anime", "title_cn", `带"引号' 和 %_\ 与 🎬`, `带"引号' 和 %_\ 与 🎬`, ""},
		{"anime", "title_cn", long, long, ""},
		{"anime", "title_cn", " " + long + " ", long, ""},
		{"anime", "title_cn", long + "字", "", "中文名最多 255 个字，现在是 256 个"},
		{"anime", "title_cn", strings.Repeat("🎬", 255), strings.Repeat("🎬", 255), ""},
		{"anime", "title_cn", "一行\n两行", "", "中文名不能换行"},
		{"anime", "title_cn", "一行\u2028两行", "", "中文名不能换行"},
		{"anime", "title_cn", "响铃\a", "", "中文名里有看不见的控制字符"},
		{"anime", "title_cn", "空\x00字符", "", "中文名里有看不见的控制字符"},
		{"anime", "studio", "一\t二", "", "制作公司里有看不见的控制字符"},
		{"anime", "description", "\n第一段\r\n第二段\r第三段\t末\n\n", "第一段\n第二段\n第三段\t末", ""},
		{"anime", "description", "响铃\a", "", "简介里有看不见的控制字符"},
		{"anime", "description", strings.Repeat("字", 16384), "", "简介最多 16383 个字，现在是 16384 个"},
		{"av", "title", "", "", "标题不能空着"}, // 列可空, 但主站拿它当卡片标题
		{"av", "actress", " , ，", "", "演员不能空着"},
		{"av", "actress", "甲， 乙、丙 ,,甲,丁 戊", "甲,乙,丙,丁 戊", ""},
		{"movie", "actors", "Robert Downey, Jr.", "Robert Downey,Jr.", ""},
		{"anime", "director", "甲, 乙", "甲, 乙", ""}, // 动画的导演整格当一个显示, 不拆
		{"anime", "release_date", "2024-02-29", "2024-02-29", ""},
		{"anime", "release_date", "2023-02-29", "", "首播不是一个真实的日期: 2023-02-29"},
		{"anime", "release_date", "2024-13-01", "", "首播不是一个真实的日期: 2024-13-01"},
		{"anime", "release_date", "2024-5-1", "", "首播不是一个真实的日期: 2024-5-1"},
		{"anime", "release_date", "2024", "", "首播不是一个真实的日期: 2024"},
		{"anime", "release_date", "0002-01-01", "", "首播的年份应在 1900 到 2100 之间"},
		{"anime", "release_date", "2101-01-01", "", "首播的年份应在 1900 到 2100 之间"},
		{"anime", "release_date", "", "", ""},
		{"album", "release_date", "2019", "2019", ""},
		{"album", "release_date", "2019-05", "2019-05", ""},
		{"album", "release_date", " 2019-05-31 ", "2019-05-31", ""},
		{"album", "release_date", "2019-06-31", "", "发行不是一个真实的日期: 2019-06-31"},
		{"album", "release_date", "2019年", "", "发行不是一个真实的日期: 2019年"},
		{"anime", "season", "2026春", "2026春", ""},
		{"anime", "season", "", "", ""},
		{"anime", "season", "2026 春", "", "季度要写成 2026春 这样 (冬 / 春 / 夏 / 秋)"},
		{"anime", "season", "2026spring", "", "季度要写成 2026春 这样 (冬 / 春 / 夏 / 秋)"},
		{"voice", "season", "255", "255", ""},
		{"voice", "season", "256", "", "第几季应是 1 到 255 的整数"},
		{"voice", "season", "0", "", "第几季应是 1 到 255 的整数"},
		{"threed", "volume", "007", "7", ""},
		{"threed", "volume", "1.5", "", "第几卷应是 1 到 9999 的整数"},
		{"threed", "volume", "-1", "", "第几卷应是 1 到 9999 的整数"},
		{"threed", "volume", "", "", ""},
		{"anime", "anime_type", "OVA", "OVA", ""},
		{"anime", "anime_type", "ova", "", "形式没有这个选项: ova"},
		{"anime", "anime_type", "", "", ""},
		{"voice", "voice_type", "", "", "形式不能空着"},
		{"album", "album_type", "", "", "形式不能空着"},
		{"movie", "country", "GB, US", "GB,US", ""},
		{"movie", "country", "US,GB,US", "US,GB", ""},
		{"movie", "country", "GB,ZZ", "", "国家 / 地区没有这个选项: ZZ"},
		{"movie", "country", "", "", ""},
		{"drama", "country", "CN,HK", "", "国家 / 地区没有这个选项: CN,HK"},
		{"movie", "language", "cn", "cn", ""},
		{"movie", "language", "CN", "", "语言没有这个选项: CN"},
	} {
		got, err := mustField(t, tc.mediaType, tc.key).normalize(tc.raw)
		name := fmt.Sprintf("%s.%s %.20q", tc.mediaType, tc.key, tc.raw)
		if tc.refused == "" {
			if err != nil || got != tc.want {
				t.Errorf("%s: 得到 %.40q (%v), 期望 %.40q", name, got, err, tc.want)
			}
			continue
		}
		var invalid invalidQueryError
		if !errors.As(err, &invalid) || err.Error() != tc.refused {
			t.Errorf("%s: 应拒绝并说「%s」, 实际 %.40q (%v)", name, tc.refused, got, err)
		}
	}
}

// 写进哪几列: 大多数就是它自己, 清空写 NULL; 专辑的日期另记精度; 音声的简介另记来源。
func TestWorkField_写进哪几列(t *testing.T) {
	for _, tc := range []struct {
		mediaType, key, value string
		want                  []columnValue
	}{
		{"anime", "studio", "社", []columnValue{{"studio", "社"}}},
		{"anime", "studio", "", []columnValue{{"studio", nil}}},
		{"anime", "description", "简介", []columnValue{{"description", "简介"}}},
		{"album", "release_date", "2019", []columnValue{{"release_date", "2019-01-01"}, {"date_precision", "year"}}},
		{"album", "release_date", "2019-05", []columnValue{{"release_date", "2019-05-01"}, {"date_precision", "month"}}},
		{"album", "release_date", "2019-05-31", []columnValue{{"release_date", "2019-05-31"}, {"date_precision", "day"}}},
		{"album", "release_date", "", []columnValue{{"release_date", nil}, {"date_precision", "day"}}},
		{"voice", "description", "简介", []columnValue{{"description", "简介"}, {"description_source", "manual"}}},
		{"voice", "description", "", []columnValue{{"description", nil}, {"description_source", nil}}},
	} {
		if got := mustField(t, tc.mediaType, tc.key).columns(tc.value); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s.%s = %q: 得到 %v, 期望 %v", tc.mediaType, tc.key, tc.value, got, tc.want)
		}
	}
}

func TestWorkField_怎么显示(t *testing.T) {
	for _, tc := range []struct{ mediaType, key, value, want string }{
		{"movie", "country", "GB,US", "英国、美国"},
		{"movie", "country", "GB,XX", "英国、XX"},
		{"movie", "language", "cn", "粤语"},
		{"drama", "country", "CN", "中国"},
		{"drama", "drama_type", "Web", "网络剧"},
		{"anime", "anime_type", "Movie", "剧场版"},
		{"movie", "actors", "甲,乙", "甲,乙"},
		{"anime", "studio", "", ""},
	} {
		if got := mustField(t, tc.mediaType, tc.key).display(tc.value); got != tc.want {
			t.Errorf("%s.%s = %q: 得到 %q, 期望 %q", tc.mediaType, tc.key, tc.value, got, tc.want)
		}
	}
}

// 入库时用来认作品的列、封面、跟着文件走的列都不在清单里; 每一类都有标题, 有简介列与日期列的都能补。
func TestWorkField_清单(t *testing.T) {
	locked := []string{"id", "code", "media_folder", "dmm_cid", "tmdb_id", "season_number", "imdb_id", "source_md5", "source_code", "mb_release_group_id", "mb_release_id",
		"cover_url", "cover_path", "backdrop_url", "total_episodes", "is_completed", "media_format", "view_count", "play_count", "favorite_count", "rating",
		"primary_artist_id", "artist_credit", "artist_display", "description_source", "date_precision", "created_at", "updated_at"}
	for _, table := range mediaTables {
		rule := table.editRule()
		if rule.Locked == "" {
			t.Errorf("%s 没写哪些不能改", table.Type)
		}
		seen := map[string]bool{}
		for _, f := range rule.Fields {
			if slices.Contains(locked, f.Key) {
				t.Errorf("%s.%s 不该能改", table.Type, f.Key)
			}
			if seen[f.Key] {
				t.Errorf("%s.%s 写了两遍", table.Type, f.Key)
			}
			seen[f.Key] = true
		}
		if f, ok := table.field(table.TitleCol); !ok || !f.Required || !f.OneByOne {
			t.Errorf("%s 的标题要能改、不能清空、不能批量填: %+v", table.Type, f)
		}
		for _, col := range []string{table.DescCol, table.DateCol} {
			if col != "" && !seen[col] {
				t.Errorf("%s.%s 算资料缺口却没法补", table.Type, col)
			}
		}
	}
}

// 清单与库里的列逐一对得上: 有这一列、长度就是列宽、不能空的都标了不能清空、枚举值一个不多一个不少。
func TestDB_WorkField_与表结构一致(t *testing.T) {
	db := testdb.Open(t)
	enumValue := regexp.MustCompile(`'([^']*)'`)
	for _, table := range mediaTables {
		for _, f := range table.editRule().Fields {
			var col struct {
				DataType, ColumnType, Nullable string
				Length                         *int64
			}
			if err := db.Raw("SELECT data_type AS data_type, column_type AS column_type, is_nullable AS nullable, character_maximum_length AS length FROM information_schema.columns WHERE table_schema = DATABASE() AND table_name = ? AND column_name = ?",
				table.Table, f.Key).Scan(&col).Error; err != nil {
				t.Fatal(err)
			}
			name := table.Type + "." + f.Key
			if col.DataType == "" {
				t.Errorf("%s: 表里没有这一列", name)
				continue
			}
			if col.Nullable == "NO" && !f.Required {
				t.Errorf("%s: 列不能空, 清单却允许清空", name)
			}
			switch col.DataType {
			case "varchar":
				// 单选的值都是固定的短代码, 只看放不放得下
				if f.Kind == kindOption {
					for _, o := range f.Options {
						if int64(len(o.Value)) > *col.Length {
							t.Errorf("%s: 选项 %s 放不进 %s", name, o.Value, col.ColumnType)
						}
					}
				} else if int64(f.MaxLength) != *col.Length {
					t.Errorf("%s: 清单写最多 %d 个字, 列是 %s", name, f.MaxLength, col.ColumnType)
				}
			case "text":
				if int64(f.MaxLength) != *col.Length/4 {
					t.Errorf("%s: 清单写最多 %d 个字, 列是 %s", name, f.MaxLength, col.ColumnType)
				}
			case "enum":
				var want, got []string
				for _, m := range enumValue.FindAllStringSubmatch(col.ColumnType, -1) {
					want = append(want, m[1])
				}
				for _, o := range f.Options {
					got = append(got, o.Value)
				}
				if !slices.Equal(got, want) || f.Kind != kindOption {
					t.Errorf("%s: 选项 %v 与列 %s 不一致", name, got, col.ColumnType)
				}
			case "date":
				if f.Kind != kindDate && f.Kind != kindPartialDate {
					t.Errorf("%s: 日期列的形式是 %s", name, f.Kind)
				}
			case "int", "tinyint":
				if limit := map[string]int{"int": 1<<31 - 1, "tinyint": 255}[col.DataType]; f.Kind != kindNumber || f.MaxNumber < 1 || f.MaxNumber > limit {
					t.Errorf("%s: 数字上限 %d 放不进 %s", name, f.MaxNumber, col.ColumnType)
				}
			default:
				t.Errorf("%s: 没想到的列类型 %s", name, col.ColumnType)
			}
		}
	}
}
