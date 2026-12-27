package admin

import (
	"cmp"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/bukahou/geass/pkg/operationlog"
	"github.com/bukahou/geass/pkg/permission"
)

// 操作记录怎么写给人看: 一句「lead + 对象 + tail」, 展开后每个对象改前改后。
//
// ⚠️ 句子里只有叫法 (改了标题、简介), 没有内容: 私密作品的标题与简介只出现在对象的名字和改前改后里, 由前端按「隐藏」开关决定显不显示。
// 记录是当时写下的, 里面的字段、类型后来可能没了, 所以认不出的一律原样给, 不报错。

type operationKind int

const (
	operationQuality operationKind = iota + 1
	operationWork
	operationAccount
	operationCache
)

// operationRule 一种操作怎么写。
type operationRule struct {
	kind operationKind
	// sentence 按第一个对象的改前改后写; keys = 整次操作改到的字段 (只有改资料用得到)
	sentence func(first operationRow, keys []string) (lead, tail string)
	changes  func(row operationRow) []OperationChange
}

// OperationChange 改了哪一项, 改前改后。空 = 没填。
type OperationChange struct{ Label, Before, After string }

var operationRules = map[string]operationRule{
	qualityMarkAction:                   {operationQuality, qualitySentence, qualityChanges},
	workEditAction:                      {operationWork, workSentence, workChanges},
	workBulkEditAction:                  {operationWork, workSentence, workChanges},
	operationlog.ActionPermissionGrant:  {operationAccount, permissionSentence, permissionChanges},
	operationlog.ActionPermissionRevoke: {operationAccount, permissionSentence, permissionChanges},
	operationlog.ActionStatusChange:     {operationAccount, statusSentence, statusChanges},
	operationlog.ActionDeviceRevoke:     {operationAccount, deviceSentence, deviceChanges},
	operationlog.ActionDeviceRevokeAll:  {operationAccount, allDevicesSentence, deviceChanges},
	operationlog.ActionLockoutRelease:   {operationAccount, lockoutSentence, lockoutChanges},
	operationlog.ActionAccountCreate:    {operationAccount, accountCreateSentence, accountCreateChanges},
	operationlog.ActionSetupCodeIssue:   {operationAccount, setupCodeSentence, setupCodeChanges},
	cachePurgeAction:                    {operationCache, cacheSentence, cacheChanges},
}

// actionsOf 一个分类里的全部操作。
func actionsOf(kind operationKind) []string {
	var out []string
	for action, rule := range operationRules {
		if rule.kind == kind {
			out = append(out, action)
		}
	}
	slices.Sort(out)
	return out
}

// decodeState 解不开的给零值。
func decodeState[T any](raw string) T {
	var out T
	if json.Unmarshal([]byte(raw), &out) != nil {
		var zero T
		return zero
	}
	return out
}

const operationTextLimit = 120 // 改前改后最多给几个字

func clipText(s string) string {
	if utf8.RuneCountInString(s) <= operationTextLimit {
		return s
	}
	return string([]rune(s)[:operationTextLimit]) + "…"
}

// ---- 画质标记 ----

var markNames = map[qualityMark]string{markNone: "没处理", markReplace: "要换源", markAccepted: "就这样"}

func qualitySentence(first operationRow, _ []string) (string, string) {
	mark := decodeState[markState](first.AfterState).Mark
	if mark == markNone {
		return "撤销了", "的画质标记"
	}
	return "把", "标成了「" + markNames[mark] + "」"
}

func qualityChanges(row operationRow) []OperationChange {
	before, after := decodeState[markState](row.BeforeState), decodeState[markState](row.AfterState)
	return []OperationChange{{"画质标记", markNames[before.Mark], markNames[after.Mark]}}
}

// ---- 改资料 ----

const tagsKey = "tags"

// sortedFieldKeys 去重并按表单上的次序排; 标签在最后, 认不出的在它后面。
func sortedFieldKeys(mediaType string, keys []string) []string {
	fields := workEditRules[mediaType].Fields
	rank := func(key string) int {
		if i := slices.IndexFunc(fields, func(f workField) bool { return f.Key == key }); i >= 0 {
			return i
		}
		if key == tagsKey {
			return len(fields)
		}
		return len(fields) + 1
	}
	out := slices.Clone(keys)
	slices.SortFunc(out, func(a, b string) int {
		if d := rank(a) - rank(b); d != 0 {
			return d
		}
		return strings.Compare(a, b)
	})
	return slices.Compact(out)
}

func fieldLabel(mediaType, key string) string {
	if key == tagsKey {
		return "标签"
	}
	if f, ok := (mediaTable{Type: mediaType}).field(key); ok {
		return f.Label
	}
	return key
}

func workSentence(first operationRow, keys []string) (string, string) {
	var labels []string
	for _, key := range sortedFieldKeys(first.TargetType, keys) {
		labels = append(labels, fieldLabel(first.TargetType, key))
	}
	return "改了", "的" + strings.Join(labels, "、")
}

func workChanges(row operationRow) []OperationChange {
	before, after := decodeState[map[string]json.RawMessage](row.BeforeState), decodeState[map[string]json.RawMessage](row.AfterState)
	keys := make([]string, 0, len(after))
	for key := range after {
		keys = append(keys, key)
	}
	var out []OperationChange
	for _, key := range sortedFieldKeys(row.TargetType, keys) {
		out = append(out, OperationChange{
			Label: fieldLabel(row.TargetType, key), Before: fieldText(row.TargetType, key, before[key]), After: fieldText(row.TargetType, key, after[key]),
		})
	}
	return out
}

func fieldText(mediaType, key string, raw json.RawMessage) string {
	if key == tagsKey {
		var names []string
		for _, tag := range decodeState[[]loggedTag](string(raw)) {
			names = append(names, tag.Name)
		}
		return clipText(strings.Join(names, "、"))
	}
	value := decodeState[string](string(raw))
	if f, ok := (mediaTable{Type: mediaType}).field(key); ok {
		value = f.display(value)
	}
	return clipText(value)
}

// ---- 账号与登录 ----

func permissionSentence(first operationRow, _ []string) (string, string) {
	state := decodeState[operationlog.PermissionState](first.AfterState)
	name := "「" + permission.Label(state.Permission) + "」"
	if state.Granted {
		return "给了", name + "权限"
	}
	return "收回了", "的" + name + "权限"
}

func permissionChanges(row operationRow) []OperationChange {
	held := map[bool]string{true: "有", false: "没有"}
	before, after := decodeState[operationlog.PermissionState](row.BeforeState), decodeState[operationlog.PermissionState](row.AfterState)
	return []OperationChange{{"「" + permission.Label(after.Permission) + "」权限", held[before.Granted], held[after.Granted]}}
}

var statusNames = map[string]string{"active": "正常", "banned": "已封禁", "inactive": "已停用"}

func statusName(status string) string {
	if name, ok := statusNames[status]; ok {
		return name
	}
	return status
}

func statusSentence(first operationRow, _ []string) (string, string) {
	before, after := decodeState[operationlog.StatusState](first.BeforeState).Status, decodeState[operationlog.StatusState](first.AfterState).Status
	switch {
	case after == "banned":
		return "封禁了", ""
	case after == "active" && before == "banned":
		return "解除了", "的封禁"
	default:
		return "把", "的账号状态改成了" + statusName(after)
	}
}

func statusChanges(row operationRow) []OperationChange {
	before, after := decodeState[operationlog.StatusState](row.BeforeState), decodeState[operationlog.StatusState](row.AfterState)
	return []OperationChange{{"账号状态", statusName(before.Status), statusName(after.Status)}}
}

const unknownDevice = "一台认不出的设备"

func deviceSentence(first operationRow, _ []string) (string, string) {
	if name := decodeState[operationlog.DevicesState](first.BeforeState).Name; name != "" {
		return "让", "的 " + name + " 退出了登录"
	}
	return "让", "的" + unknownDevice + "退出了登录"
}

func allDevicesSentence(first operationRow, _ []string) (string, string) {
	return "让", fmt.Sprintf("的全部 %d 台设备退出了登录", decodeState[operationlog.DevicesState](first.BeforeState).Count)
}

func deviceChanges(row operationRow) []OperationChange {
	before := decodeState[operationlog.DevicesState](row.BeforeState)
	text := fmt.Sprintf("登录中 (%d 台)", before.Count)
	if row.Action == operationlog.ActionDeviceRevoke {
		text = cmp.Or(before.Name, unknownDevice) + " 登录中"
	}
	return []OperationChange{{"设备", text, "已退出"}}
}

// 解锁先记后做: 没解成的另有一条, 改后仍是锁着的。
func lockoutSentence(first operationRow, _ []string) (string, string) {
	if decodeState[operationlog.LockoutState](first.AfterState).Locked {
		return "没能解开", "的登录锁定 (出错了)"
	}
	return "解开了", "的登录锁定"
}

func lockoutChanges(row operationRow) []OperationChange {
	after := "已解开"
	if decodeState[operationlog.LockoutState](row.AfterState).Locked {
		after = "没有解开"
	}
	return []OperationChange{{"登录锁定", fmt.Sprintf("锁着 (输错 %d 次)", decodeState[operationlog.LockoutState](row.BeforeState).Failures), after}}
}

func accountCreateSentence(operationRow, []string) (string, string) { return "新建了账号", "" }

func accountCreateChanges(row operationRow) []OperationChange {
	return []OperationChange{{"用户名", "", clipText(decodeState[operationlog.AccountState](row.AfterState).Username)}}
}

// 发设定码也是先记后做: 没发成的另有一条, 改后仍是没发。
func setupCodeSentence(first operationRow, _ []string) (string, string) {
	switch state := decodeState[operationlog.SetupCodeState](first.AfterState); {
	case !state.Issued:
		return "没能给", "发出设定码 (出错了)"
	case state.Revoked:
		return "重置了", "的密码: 旧密码作废, 全部设备退出登录, 并发了设定码"
	default:
		return "给", "发了设定码"
	}
}

func setupCodeChanges(row operationRow) []OperationChange {
	state := decodeState[operationlog.SetupCodeState](row.AfterState)
	issued := "没有发出"
	if state.Issued {
		issued = "已发出, 等本人设密码"
	}
	out := []OperationChange{{"设定码", "", issued}}
	if state.Issued && state.Revoked {
		out = append(out, OperationChange{"旧密码", "", "已作废"})
	}
	return out
}

// ---- 运维 ----

func cacheSentence(first operationRow, _ []string) (string, string) {
	return "清除了", fmt.Sprintf("缓存 (%d 条)", decodeState[cachePurged](first.BeforeState).Keys)
}

func cacheChanges(row operationRow) []OperationChange {
	return []OperationChange{{"缓存", fmt.Sprintf("%d 条", decodeState[cachePurged](row.BeforeState).Keys), "0 条"}}
}
