package shared

import "gorm.io/gorm"

// CounterStep 给一列计数加减 1 的更新内容 (交给 UpdateColumns), 减到 0 为止。
//
// ⚠️ updated_at 显式写回原值: 各媒体表的这一列「任何修改都自动更新」(ON UPDATE CURRENT_TIMESTAMP),
// 而主站拿它当「站内最近更新」显示 —— 有人看了、收藏了一下, 不是出了新集。
func CounterStep(column string, step int) map[string]any {
	return map[string]any{
		column:       gorm.Expr("GREATEST("+column+" + ?, 0)", step),
		"updated_at": gorm.Expr("updated_at"),
	}
}
