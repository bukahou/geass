package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/bukahou/akasha/pkg/idp/account"
	"gorm.io/gorm"

	"github.com/bukahou/geass/internal/user/model"
	"github.com/bukahou/geass/pkg/binuuid"
)

// socialAccountStore 是交给身份内核第三方登录入口的账号存储: 用户行 + 上游身份行, 只看得见第三方账号。
//
// 规则 (不按邮箱认亲、一个上游身份一个账号、并发首登复用先建好的、每次登录刷新资料) 都在内核里, 这里只管存取。
//
// ⛔ 不能把它同时交给本地账号那一边: 两边各看各的, 才不会有人给第三方账号设上口令。
type socialAccountStore struct {
	db         *gorm.DB
	users      UserRepository
	identities IdentityRepository
}

// NewSocialAccountStore 构造第三方账号的存储。
func NewSocialAccountStore(db *gorm.DB) account.Store {
	return &socialAccountStore{db: db, users: NewUserRepository(db), identities: NewIdentityRepository(db)}
}

// GetIdentity 按 (上游, 上游编号) 找身份行; 没有返回 nil 与 nil (内核的约定), 查失败返回错误, 两者不能混 ——
// 混了的话, 数据库抖一下, 老用户就被当成新人。
//
// 上游编号按字节比较: 两列的排序规则都是 utf8mb4_bin。邮箱用账号上存的那一份, 身份行自己不另存。
// ⭐ 用户行没了也照样交回身份行 (LEFT JOIN): 那是数据坏了, 由内核报错, ⛔ 不当成新人去建第二个号。
func (s *socialAccountStore) GetIdentity(ctx context.Context, provider, subject string) (*account.FederatedIdentity, error) {
	var row struct {
		model.Identity
		UpstreamEmail string
	}
	err := s.db.WithContext(ctx).
		Table("identities AS i").
		Select("i.id, i.user_id, i.provider, i.subject, i.created_at, COALESCE(u.upstream_email, '') AS upstream_email").
		Joins("LEFT JOIN users u ON u.id = i.user_id").
		Where("i.provider = ? AND i.subject = ?", provider, subject).
		Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("按上游身份找账号: %w", err)
	}
	return &account.FederatedIdentity{
		ID: row.ID, UserID: account.UserID(row.UserID.String()), Provider: row.Provider, Subject: row.Subject,
		Email: row.UpstreamEmail, CreatedAt: row.CreatedAt,
	}, nil
}

// GetUserByID 取第三方账号; 没有 (包括编号属于本地账号、编号不像 UUID) 返回 nil 与 nil。
func (s *socialAccountStore) GetUserByID(ctx context.Context, id account.UserID) (*account.User, error) {
	var u model.User
	err := s.thirdParty(ctx, id).Take(&u).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("读第三方账号: %w", err)
	}
	return toKernelUser(u), nil
}

// ExistsUsername 用户名有没有人用: 两种账号都算, 软删的也算 —— 唯一约束不看种类也不看软删,
// 漏查的话, 起出来的名字每次都撞, 这个人永远登不进来。
func (s *socialAccountStore) ExistsUsername(ctx context.Context, username string) (bool, error) {
	return s.users.ExistsByUsername(ctx, username)
}

// CreateUserWithIdentity 一个事务里建用户行与身份行, 成功后写回编号。
//
// 撞稳定键返回 account.ErrInternalIDTaken, 撞身份或用户名是别的错误: 内核对两种的处理不同 (改用随机的稳定键重建 /
// 复用已经建好的账号)。撞的是哪个约束靠重查, 不解析数据库的错误串。
func (s *socialAccountStore) CreateUserWithIdentity(ctx context.Context, u *account.User, fi *account.FederatedIdentity) error {
	id, err := binuuid.New()
	if err != nil {
		return fmt.Errorf("生成用户编号: %w", err)
	}
	status := model.StatusInactive
	if u.Enabled {
		status = model.StatusActive
	}
	row := &model.User{
		ID: id, Username: u.Username, Kind: model.KindThirdParty, Status: status, InternalID: nilIfEmpty(u.InternalID),
		// ⛔ 上游的邮箱只写 upstream_email: email 是用户向 geass 证明过的, 找回口令认的就是它
		UpstreamEmail: u.Email, UpstreamEmailVerified: u.EmailVerified,
		DisplayName: u.Name, AvatarURL: u.AvatarURL,
	}
	identity := &model.Identity{Provider: fi.Provider, Subject: fi.Subject}
	if err := s.identities.CreateFederatedUser(ctx, row, identity); err != nil {
		if errors.Is(err, gorm.ErrDuplicatedKey) && s.internalIDTaken(ctx, u.InternalID) {
			return fmt.Errorf("%w: %w", account.ErrInternalIDTaken, err)
		}
		return fmt.Errorf("建第三方账号: %w", err)
	}
	u.ID = account.UserID(id.String())
	fi.ID, fi.UserID, fi.CreatedAt = identity.ID, u.ID, identity.CreatedAt
	return nil
}

// internalIDTaken 稳定键是不是已经有人用了。查不了时按没有算: 内核接着重查上游身份, 查不到就如实报这次建号失败。
func (s *socialAccountStore) internalIDTaken(ctx context.Context, internalID string) bool {
	if internalID == "" {
		return false
	}
	var n int64
	err := s.db.WithContext(ctx).Model(&model.User{}).Where(model.ColUserInternalID+" = ?", internalID).Count(&n).Error
	return err == nil && n > 0
}

// UpdateProfile 用上游这次给的资料覆盖名字、头像与上游邮箱; 用户名、状态与 email 不动。
func (s *socialAccountStore) UpdateProfile(ctx context.Context, id account.UserID, p account.Profile) error {
	err := s.thirdParty(ctx, id).Model(&model.User{}).Updates(map[string]any{
		model.ColUserUpstreamEmail:         p.Email,
		model.ColUserUpstreamEmailVerified: p.EmailVerified,
		model.ColUserDisplayName:           p.Name,
		model.ColUserAvatarURL:             p.AvatarURL,
	}).Error
	if err != nil {
		return fmt.Errorf("刷新第三方账号的资料: %w", err)
	}
	return nil
}

// thirdParty 「这个编号的第三方账号」的查询条件。
//
// 编号是空串或不像 UUID 时按全零编号照样查一次: 不报错 (那会把「没有这个人」变成「服务出错」), 也不跳过
// (库不可用时要如实报错)。⚠️ 用原始字节而不是 binuuid.Nil: 那个类型拒绝把全零值交给数据库。
func (s *socialAccountStore) thirdParty(ctx context.Context, id account.UserID) *gorm.DB {
	uid, err := binuuid.Parse(string(id))
	if err != nil {
		uid = binuuid.Nil
	}
	return s.db.WithContext(ctx).Where(model.ColUserID+" = ? AND "+model.ColUserKind+" = ?", uid[:], model.KindThirdParty)
}

// toKernelUser 把用户行映射成内核看的视图。
func toKernelUser(u model.User) *account.User {
	out := &account.User{
		ID: account.UserID(u.ID.String()), Username: u.Username,
		Email: u.UpstreamEmail, EmailVerified: u.UpstreamEmailVerified,
		Name: u.DisplayName, AvatarURL: u.AvatarURL,
		Enabled: u.CanSignIn(),
	}
	if u.InternalID != nil {
		out.InternalID = *u.InternalID
	}
	return out
}

func nilIfEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
