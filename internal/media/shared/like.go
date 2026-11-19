package shared

import "strings"

// likeEscaper 转义 LIKE 模式里的通配符与转义符 (MySQL / TiDB 默认的 LIKE 转义符是反斜杠)。
var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// LikeContains 把用户输入变成「包含」匹配的 LIKE 参数: 输入里的 % _ \ 按字面匹配, 不当通配符。
// 返回值只能作为 `LIKE ?` 的绑定参数使用。
func LikeContains(s string) string { return "%" + likeEscaper.Replace(s) + "%" }

// LikePrefix 同 LikeContains, 匹配「以 s 开头」。
func LikePrefix(s string) string { return likeEscaper.Replace(s) + "%" }
