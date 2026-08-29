package shared

import "time"

// CacheTTL 是查询缓存的存活时长。
//
// 用具名类型而非裸 time.Duration: 各资源的 NewCachedRepository 签名里
// 已经有 ctx / repo / cache 三个参数, 再来一个裸 Duration 容易在调用处串位,
// 而串位后果是"缓存时长悄悄变成了别的数", 编译期发现不了。
type CacheTTL = time.Duration
