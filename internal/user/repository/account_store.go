package repository

import (
	"context"
	"errors"
	"fmt"

	"gorm.io/gorm"

	"github.com/bukahou/geass/internal/user/model"
	"github.com/bukahou/geass/pkg/binuuid"
	"github.com/bukahou/gokit/localauth"
)

// accountStore 实现批次四模块需要的三份存储契约:
// AccountCreator (注册) / RecoveryAddressResolver (找回) / EmailChanger (改邮箱)。
//
// 放在一个类型里是因为它们查的是同一张 users 表; 对外仍按接口分别暴露。
type accountStore struct {
	db *gorm.DB
}

// NewAccountStore 构造。
func NewAccountStore(db *gorm.DB) *accountStore { return &accountStore{db: db} }

// 编译期契约检查 —— 少实现一个方法在这里就炸, 而不是装配时。
var (
	_ localauth.AccountCreator          = (*accountStore)(nil)
	_ localauth.RecoveryAddressResolver = (*accountStore)(nil)
	_ localauth.EmailChanger            = (*accountStore)(nil)
)

// ============ AccountCreator ============

func (s *accountStore) UsernameTaken(ctx context.Context, username string) (bool, error) {
	var n int64
	err := s.db.WithContext(ctx).Model(&model.User{}).
		Where(model.ColUserUsername+" = ?", username).Count(&n).Error
	return n > 0, err
}

func (s *accountStore) EmailTaken(ctx context.Context, email string) (bool, error) {
	var n int64
	err := s.db.WithContext(ctx).Model(&model.User{}).
		Where(model.ColUserEmail+" = ?", email).Count(&n).Error
	return n > 0, err
}

// CreateAccount 建号。⛔ 不写任何权限 —— 注册即"有 user_id 无权限"。
//
// 撞唯一索引时翻译成 CodeUsernameTaken / CodeEmailTaken: 一次正常的并发撞车
// 不该被报成 500。翻译靠【重查事实】而不是解析错误串 —— 索引名会漂移, 事实不会。
func (s *accountStore) CreateAccount(ctx context.Context, acct localauth.NewAccount) (string, error) {
	id, err := binuuid.New()
	if err != nil {
		return "", fmt.Errorf("生成用户 ID 失败: %w", err)
	}
	email, hash := acct.Email, acct.PasswordHash
	u := &model.User{
		ID: id, Username: acct.Username, Kind: model.KindLocal, PasswordHash: &hash, DisplayName: acct.DisplayName,
		Email: &email,
		// ⚠️ Status 必须显式设: 零值是 StatusInactive (刻意的), 漏设 = 新用户登不进去。
		Status: model.StatusActive,
		// ⭐ 验证码已证明邮箱归属 → 已验证。这是 email_verified 从 0 变 1 的两条合法路径之一
		// (另一条是 EmailChanger.ChangeVerifiedEmail), 两条都发生在验码【之后】。
		EmailVerified: true,
	}
	if err := s.db.WithContext(ctx).Create(u).Error; err != nil {
		if !errors.Is(err, gorm.ErrDuplicatedKey) {
			return "", fmt.Errorf("建号失败: %w", err)
		}
		if taken, qerr := s.UsernameTaken(ctx, acct.Username); qerr == nil && taken {
			return "", localauth.NewError(localauth.CodeUsernameTaken, "用户名已存在")
		}
		if taken, qerr := s.EmailTaken(ctx, acct.Email); qerr == nil && taken {
			return "", localauth.NewError(localauth.CodeEmailTaken, "邮箱已被注册")
		}
		return "", fmt.Errorf("建号失败: %w", err)
	}
	return id.String(), nil
}

// ============ RecoveryAddressResolver (18.3.1 / 18.3.3 / 18.3.5) ============

// UserByVerifiedAddress ⛔ 只查 email 列, 且要求 email_verified = 1。
// ⛔ 永不查 upstream_email, 永不 COALESCE —— 见 account_store_test.go 的钉死测试。
func (s *accountStore) UserByVerifiedAddress(ctx context.Context, address string) (string, bool, error) {
	var u model.User
	err := s.db.WithContext(ctx).
		Where(model.ColUserEmail+" = ? AND "+model.ColUserEmailVerified+" = 1", address).
		Take(&u).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("按恢复地址查用户失败: %w", err)
	}
	return u.ID.String(), true, nil
}

func (s *accountStore) VerifiedRecoveryAddress(ctx context.Context, userID string) (string, bool, error) {
	uid, err := binuuid.Parse(userID)
	if err != nil {
		return "", false, fmt.Errorf("user_id 不是合法 UUID: %w", err)
	}
	var u model.User
	err = s.db.WithContext(ctx).Where("id = ?", uid).Take(&u).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("查用户失败: %w", err)
	}
	// ⭐ 18.3.2: 未验证 / 没有 email (联邦账号) → 没有恢复地址 → 找回不可用。
	if !u.EmailVerified || u.Email == nil || *u.Email == "" {
		return "", false, nil
	}
	return *u.Email, true, nil
}

// ============ EmailChanger (18.5.1) ============

// ChangeVerifiedEmail 【同一条 UPDATE】写 email 与 email_verified = 1, 返回旧地址。
//
// ⚠️ 旧地址的读取与写入不在一个事务里也没关系 —— 它只用于通知, 不参与任何判定。
func (s *accountStore) ChangeVerifiedEmail(ctx context.Context, userID, newEmail string) (string, error) {
	uid, err := binuuid.Parse(userID)
	if err != nil {
		return "", fmt.Errorf("user_id 不是合法 UUID: %w", err)
	}
	var u model.User
	if err := s.db.WithContext(ctx).Where("id = ?", uid).Take(&u).Error; err != nil {
		return "", fmt.Errorf("查用户失败: %w", err)
	}
	res := s.db.WithContext(ctx).Model(&model.User{}).
		Where("id = ?", uid).
		Updates(map[string]any{
			model.ColUserEmail:         newEmail,
			model.ColUserEmailVerified: true,
		})
	if res.Error != nil {
		if errors.Is(res.Error, gorm.ErrDuplicatedKey) {
			return "", localauth.NewError(localauth.CodeEmailTaken, "邮箱已被占用")
		}
		return "", fmt.Errorf("写入新邮箱失败: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		return "", fmt.Errorf("写入新邮箱失败: 用户 %s 不存在", userID)
	}
	return u.EmailOrEmpty(), nil
}
