// Package mediatype 是作品类型的唯一登记处: 有哪几类、两种写法、哪些只在私密空间里。
//
// 各服务自己收哪几类 (音乐没有观看历史、只有连载能追) 由各服务声明, 但类型名一律引用这里的常量。
//
// # 加一类作品
//
// 在 kinds 里加一行, 再在对外契约 (gateway-v2.yaml 的 MediaType) 里加同一个对外名。
// 其余要改的地方由测试指出: usage_test.go 会列出每一处还没有处理这一类的 switch 与登记表。
package mediatype

import "slices"

// 类型名: 服务之间的请求、数据库的 media_type 列、后台登记表都用这一套。
const (
	Anime    = "anime"
	Drama    = "drama"
	Movie    = "movie"
	Album    = "album"
	Song     = "song"
	AV       = "av"
	UraAnime = "ura_anime"
	Threed   = "threed"
	Clip     = "clip"
	Voice    = "voice"
)

// Kind 一类作品。
type Kind struct {
	// Name 类型名 (上面的常量)。
	Name string
	// PublicName 对外接口与网址里的写法。只有里番两边不同: 库里带下划线, 改库要迁移全部历史行, 改对外名会影响客户端。
	PublicName string
	// Private 只在私密空间里出现, 要有 permission.ContentAdult 才看得到。
	Private bool
}

// kinds 的顺序是「全部类型」的固定顺序。
var kinds = []Kind{
	{Name: Anime, PublicName: "anime"},
	{Name: Drama, PublicName: "drama"},
	{Name: Movie, PublicName: "movie"},
	{Name: Album, PublicName: "album"},
	{Name: Song, PublicName: "song"},
	{Name: AV, PublicName: "av", Private: true},
	{Name: UraAnime, PublicName: "uraanime", Private: true},
	{Name: Threed, PublicName: "threed", Private: true},
	{Name: Clip, PublicName: "clip", Private: true},
	{Name: Voice, PublicName: "voice", Private: true},
}

// All 全部类型, 顺序固定。
func All() []Kind { return slices.Clone(kinds) }

// Private 只在私密空间里出现的类型, 顺序同 All。
func Private() []Kind {
	return slices.DeleteFunc(All(), func(k Kind) bool { return !k.Private })
}

// Find 按类型名找; 不认识的 ok = false。
func Find(name string) (Kind, bool) {
	return find(func(k Kind) bool { return k.Name == name })
}

// FindPublic 按对外的写法找; 不认识的 ok = false。
func FindPublic(publicName string) (Kind, bool) {
	return find(func(k Kind) bool { return k.PublicName == publicName })
}

func find(match func(Kind) bool) (Kind, bool) {
	i := slices.IndexFunc(kinds, match)
	if i < 0 {
		return Kind{}, false
	}
	return kinds[i], true
}
