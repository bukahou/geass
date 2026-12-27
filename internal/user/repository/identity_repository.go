package repository

import (
	"context"
	"fmt"

	"gorm.io/gorm"

	"github.com/bukahou/geass/internal/user/model"
	"github.com/bukahou/geass/pkg/binuuid"
)

// IdentityRepository 封装 identities 表的数据访问。
type IdentityRepository interface {
	// GetByProviderSubject 按上游身份查关联; 没有返回 gorm.ErrRecordNotFound (新面孔的正常情况)。
	GetByProviderSubject(ctx context.Context, provider, subject string) (*model.Identity, error)

	// CreateFederatedUser 在【一个事务里】建号并建立身份关联。
	//
	// 为什么这个方法在 identity 仓而不是 user 仓: 它创建的是"一个第三方账号",
	// 而第三方账号【本质上就是 users 行 + identities 行这一对】—— 单独存在任何
	// 一半都是坏数据。放在哪一边都会显得越界, 放在这里至少名字说清了它干什么。
	CreateFederatedUser(ctx context.Context, u *model.User, id *model.Identity) error

	// FindProvider 这个账号经哪个上游登录; 没有身份行时是空串。
	FindProvider(ctx context.Context, userID binuuid.ID) (string, error)
}

type identityRepository struct {
	db *gorm.DB
}

func NewIdentityRepository(db *gorm.DB) IdentityRepository {
	return &identityRepository{db: db}
}

func (r *identityRepository) GetByProviderSubject(ctx context.Context, provider, subject string) (*model.Identity, error) {
	var id model.Identity
	err := r.db.WithContext(ctx).
		Where("provider = ? AND subject = ?", provider, subject).
		First(&id).Error
	if err != nil {
		return nil, err
	}
	return &id, nil
}

func (r *identityRepository) FindProvider(ctx context.Context, userID binuuid.ID) (string, error) {
	var providers []string
	err := r.db.WithContext(ctx).Model(&model.Identity{}).Where("user_id = ?", userID).Order("id DESC").Limit(1).Pluck("provider", &providers).Error
	if err != nil {
		return "", fmt.Errorf("查询账号经哪个上游登录: %w", err)
	}
	if len(providers) == 0 {
		return "", nil
	}
	return providers[0], nil
}

// CreateFederatedUser 见接口注释。
//
// # 为什么必须是事务
//
// akasha 侧踩过这个坑 (2026-08-18 修复), 原样搬过来避免重演:
//
//	两次独立插入 → 并发首登时两个请求都查不到 identity → 都建 user →
//	第二个建 identity 撞唯一索引失败, 而【第一个的 users 行已经落库】——
//	留下一条占着 username、却没有任何 identity 指向它的孤儿记录,
//	而且下次同一个上游身份登录还会再建一条新的。
//
// 唯一索引挡住了重复关联, 挡不住这个。事务让两步同生共死。
func (r *identityRepository) CreateFederatedUser(ctx context.Context, u *model.User, id *model.Identity) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		userTx := tx
		// ⚠️ Email 现在是 *string, nil 即 NULL —— 唯一索引【只豁免 NULL, 不豁免空串】。
		// 改成指针之后这个 Omit 理论上已非必需 (GORM 会写 NULL), 但保留它:
		// 它同时挡住了"某处把 Email 设成了指向空串的指针"这种写法。
		if u.Email == nil || *u.Email == "" {
			userTx = tx.Omit("email")
		}
		if err := userTx.Create(u).Error; err != nil {
			return err
		}
		// 主键由上一步填回, 关联行才知道该指向谁
		id.UserID = u.ID
		return tx.Create(id).Error
	})
}
