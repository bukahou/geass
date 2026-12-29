package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/bukahou/akasha/pkg/idp/account"
	"github.com/bukahou/akasha/pkg/idp/localaccount"
	"gorm.io/gorm"

	"github.com/bukahou/geass/internal/user/model"
	"github.com/bukahou/geass/pkg/binuuid"
	"github.com/bukahou/geass/pkg/operationlog"
)

// LocalAccountStore 是交给身份内核本地账号入口的用户表: 读用户、按标识找人、改标识、建号、口令。只看得见本地账号 (kind = 1)。
//
// ⛔ 不能把它交给第三方登录入口, 也不能反过来: 读得到第三方账号, 找回与设定码就能给它设上一个口令, 等于账号被接管。
// 规则 (口令怎么校验、锁定、验证码、谁能改什么) 都在内核里, 这里只管存取。
//
// ⚠️ 收到的 ctx 可能比请求活得久 (写口令、踢会话这一串不随请求取消), 不能依赖请求结束就没了的东西。
type LocalAccountStore struct {
	db *gorm.DB
}

// NewLocalAccountStore 构造本地账号的存储。
func NewLocalAccountStore(db *gorm.DB) *LocalAccountStore { return &LocalAccountStore{db: db} }

var (
	_ localaccount.UserReader       = (*LocalAccountStore)(nil)
	_ localaccount.IdentifierStore  = (*LocalAccountStore)(nil)
	_ localaccount.LocalUserCreator = (*LocalAccountStore)(nil)
	_ localaccount.PasswordStore    = (*LocalAccountStore)(nil)
)

// local 「这个编号的本地账号」的查询条件。
//
// 编号是空串或不像 UUID 时按全零编号照样查一次 (内核按登录名找不到人时也用空编号走一遍, 让请求的往返次数不随账号在不在而变):
// 不报错 (那会把「用户名不对」变成「服务出错」), 也不跳过 (库不可用时要如实报错)。
// ⚠️ 用原始字节而不是 binuuid.Nil: 那个类型拒绝把全零值交给数据库。
func (s *LocalAccountStore) local(ctx context.Context, id account.UserID) *gorm.DB {
	uid, err := binuuid.Parse(string(id))
	if err != nil {
		uid = binuuid.Nil
	}
	return s.db.WithContext(ctx).Model(&model.User{}).Where(model.ColUserID+" = ? AND "+model.ColUserKind+" = ?", uid[:], model.KindLocal)
}

// find 取这个编号的本地账号。
func (s *LocalAccountStore) find(ctx context.Context, id account.UserID) (u model.User, found bool, err error) {
	err = s.local(ctx, id).Take(&u).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return model.User{}, false, nil
	}
	if err != nil {
		return model.User{}, false, fmt.Errorf("读本地账号: %w", err)
	}
	return u, true, nil
}

// ============ 读用户 ============

// GetLocalUser 取本地账号; 没有 (包括编号属于第三方账号) 返回 nil 与 nil。停用与软删都算不能用。
func (s *LocalAccountStore) GetLocalUser(ctx context.Context, id account.UserID) (*account.User, error) {
	u, found, err := s.find(ctx, id)
	if !found || err != nil {
		return nil, err // 接口约定: 没有时是 nil 与 nil
	}
	return &account.User{
		ID: account.UserID(u.ID.String()), Username: u.Username, Email: u.EmailOrEmpty(), EmailVerified: u.EmailVerified,
		Name: u.DisplayName, AvatarURL: u.AvatarURL, Enabled: u.CanSignIn(),
	}, nil
}

// ============ 标识 ============

// FindByIdentifier 按用户名或邮箱找本地账号。⛔ 没验证过的邮箱不拿来找人: 找回会落到一个没证明过拿得到这个地址的账号上。
//
// 比较规则是列的排序规则 (不分大小写), 所以只交回是谁, 不交回存着的写法。停用的、软删的也交回:
// 能不能登录由内核在口令对了之后看, 而它们的名字仍然占着唯一约束。
func (s *LocalAccountStore) FindByIdentifier(ctx context.Context, id localaccount.Identifier) (localaccount.IdentifierOwner, bool, error) {
	q := s.db.WithContext(ctx).Model(&model.User{}).Select(model.ColUserID).Where(model.ColUserKind+" = ?", model.KindLocal)
	switch id.Kind {
	case localaccount.IdentifierUsername:
		q = q.Where(model.ColUserUsername+" = ?", id.Value)
	case localaccount.IdentifierEmail:
		q = q.Where(model.ColUserEmail+" = ? AND "+model.ColUserEmailVerified+" = 1", id.Value)
	default:
		return localaccount.IdentifierOwner{}, false, fmt.Errorf("不认识的标识种类 %q", id.Kind)
	}
	var u model.User
	err := q.Take(&u).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return localaccount.IdentifierOwner{}, false, nil
	}
	if err != nil {
		return localaccount.IdentifierOwner{}, false, fmt.Errorf("按标识找本地账号: %w", err)
	}
	return localaccount.IdentifierOwner{UserID: account.UserID(u.ID.String()), Verified: true}, true, nil
}

// ListIdentifiers 一个本地账号的用户名与邮箱; 没有这个账号时是空的, 不报错。
func (s *LocalAccountStore) ListIdentifiers(ctx context.Context, id account.UserID) ([]localaccount.IdentifierInfo, error) {
	u, found, err := s.find(ctx, id)
	if !found || err != nil {
		return nil, err
	}
	out := []localaccount.IdentifierInfo{{Kind: localaccount.IdentifierUsername, Value: u.Username, Verified: true}}
	if email := u.EmailOrEmpty(); email != "" {
		out = append(out, localaccount.IdentifierInfo{Kind: localaccount.IdentifierEmail, Value: email, Verified: u.EmailVerified})
	}
	return out, nil
}

// SaveIdentifier 改用户名或邮箱; 邮箱与「验证过没有」在同一条语句里写。撞唯一约束时说是哪一种。
func (s *LocalAccountStore) SaveIdentifier(ctx context.Context, id account.UserID, info localaccount.IdentifierInfo) error {
	var set map[string]any
	var taken error
	switch info.Kind {
	case localaccount.IdentifierUsername:
		set, taken = map[string]any{model.ColUserUsername: info.Value}, errUsernameTaken
	case localaccount.IdentifierEmail:
		set, taken = map[string]any{model.ColUserEmail: info.Value, model.ColUserEmailVerified: info.Verified}, errEmailTaken
	default:
		return fmt.Errorf("不认识的标识种类 %q", info.Kind)
	}
	res := s.local(ctx, id).Updates(set)
	if errors.Is(res.Error, gorm.ErrDuplicatedKey) {
		return taken // 一条语句只写了这一种标识, 撞的只能是它
	}
	if res.Error != nil {
		return fmt.Errorf("改本地账号的标识: %w", res.Error)
	}
	if res.RowsAffected == 0 { // 没有这个人, 或者写的值与原来完全相同
		if _, found, err := s.find(ctx, id); err != nil || !found {
			return fmt.Errorf("改标识时账号不在了: %w", errors.Join(ErrUserNotFound, err))
		}
	}
	return nil
}

var (
	errUsernameTaken = localaccount.NewError(localaccount.CodeUsernameTaken, "用户名已被占用")
	errEmailTaken    = localaccount.NewError(localaccount.CodeEmailTaken, "邮箱已被占用")
)

// ============ 建号 ============

// CreatedByAdmin 管理员建号时, 随账号在同一个事务里做的事。经内核的 AppData 原样交到 CreateLocalUser。
type CreatedByAdmin struct {
	// Actor 动手的人, 记进操作记录
	Actor binuuid.ID
	// Confirm 写用户行之前在事务里再确认一次 (他此刻还是管理员); 返回错误就不建
	Confirm func(ctx context.Context, tx *AccountTx) error
}

// CreateLocalUser 建一个本地账号。⛔ 不写任何权限; ⛔ 不写口令列 (占位值也不要): 口令由内核接着写, 它只认「此刻没有口令」。
//
// 撞的是哪个唯一约束靠重查, 不解析数据库的错误串: 索引名会漂移, 「这个名字有没有人用」不会。
func (s *LocalAccountStore) CreateLocalUser(ctx context.Context, in localaccount.NewLocalUser) (account.UserID, error) {
	id, err := binuuid.New()
	if err != nil {
		return "", fmt.Errorf("生成用户编号: %w", err)
	}
	name := in.Name
	if name == "" {
		name = in.Username
	}
	row := &model.User{
		ID: id, Username: in.Username, Kind: model.KindLocal, DisplayName: name,
		Email: nilIfEmpty(in.Email), EmailVerified: in.EmailVerified && in.Email != "",
		// ⚠️ 必须显式设: 零值是「停用」 (刻意的), 漏设 = 新用户登不进去
		Status: model.StatusActive,
	}
	if by, ok := in.AppData.(CreatedByAdmin); ok {
		err = s.createByAdmin(ctx, row, by)
	} else {
		err = s.db.WithContext(ctx).Create(row).Error
	}
	if err == nil {
		return account.UserID(id.String()), nil
	}
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		// ⭐ 两种账号共用唯一约束: 第三方账号占着的名字也算
		for _, c := range []struct {
			column, value string
			taken         error
		}{{model.ColUserUsername, in.Username, errUsernameTaken}, {model.ColUserEmail, in.Email, errEmailTaken}} {
			var n int64
			if qerr := s.db.WithContext(ctx).Model(&model.User{}).Where(c.column+" = ?", c.value).Count(&n).Error; qerr == nil && n > 0 {
				return "", c.taken
			}
		}
	}
	return "", fmt.Errorf("建本地账号: %w", err)
}

func (s *LocalAccountStore) createByAdmin(ctx context.Context, row *model.User, by CreatedByAdmin) error {
	_, err := NewAccountAdminRepository(s.db).RunOperation(ctx, by.Actor, operationlog.ActionAccountCreate, func(tx *AccountTx, batch *operationlog.Batch) error {
		if err := by.Confirm(ctx, tx); err != nil {
			return err
		}
		if err := tx.Users.Insert(ctx, row); err != nil {
			return err
		}
		batch.At = time.Now()
		batch.Targets = []operationlog.Target{{Type: operationlog.TargetUser, ID: row.ID.String(), After: operationlog.AccountState{Username: row.Username}}}
		return nil
	})
	return err
}

// ============ 口令 ============

// LoadPassword 没有口令、没有这个账号时返回空记录。
func (s *LocalAccountStore) LoadPassword(ctx context.Context, id account.UserID) (localaccount.PasswordRecord, error) {
	u, found, err := s.find(ctx, id)
	if !found || err != nil {
		return localaccount.PasswordRecord{}, err
	}
	noteCheckedPassword(ctx, u.ID.String(), u.HashOrEmpty())
	rec := localaccount.PasswordRecord{Hash: u.HashOrEmpty(), MustChange: u.MustChange}
	if u.PasswordChangedAt != nil {
		rec.ChangedAt = *u.PasswordChangedAt
	}
	return rec, nil
}

// hashIs 「存着的口令哈希就是这一份」: 按字节比较 (列的排序规则不分大小写, 直接比会把只差大小写的两份当成同一份);
// NULL 与空串都是「没有口令」。
const hashIs = "BINARY COALESCE(" + model.ColUserPasswordHash + ", '') = ?"

// SavePassword 只在存着的仍是 oldHash 时写, 单条带条件的更新, 按影响行数判 —— ⛔ 不能先读再写: 核对旧口令与写入之间隔着
// 一次哈希与一次外部请求, 这期间本人改了口令的话, 先写的一方要赢。
//
// ⚠️ 修改时刻往下取整到秒: 列只存到秒, 交给数据库的话会四舍五入, 可能比紧接着给这台设备建的会话还晚 ——
// 续期会拒绝「建立于改口令之前」的会话, 本人改完口令, 过一会儿就掉线。
func (s *LocalAccountStore) SavePassword(ctx context.Context, id account.UserID, oldHash string, rec localaccount.PasswordRecord) (bool, error) {
	res := s.local(ctx, id).Where(hashIs, oldHash).Updates(map[string]any{
		model.ColUserPasswordHash:      nilIfEmpty(rec.Hash),
		model.ColUserMustChange:        rec.MustChange,
		model.ColUserPasswordChangedAt: wholeSecond(rec.ChangedAt),
	})
	if res.Error != nil {
		return false, fmt.Errorf("写口令: %w", res.Error)
	}
	return res.RowsAffected == 1, nil
}

// UpgradePasswordHash 登录成功时把存量哈希换成当前的算法; 不是改口令, 修改时刻不动。
func (s *LocalAccountStore) UpgradePasswordHash(ctx context.Context, id account.UserID, oldHash, newHash string) (bool, error) {
	if oldHash == "" {
		return false, nil // 没有口令就没有可升级的
	}
	res := s.local(ctx, id).Where(hashIs, oldHash).Update(model.ColUserPasswordHash, newHash)
	if res.Error != nil {
		return false, fmt.Errorf("升级口令哈希: %w", res.Error)
	}
	return res.RowsAffected == 1, nil
}

// RemovePassword 去掉口令; 本来就没有、或没有这个账号时也算成功。
func (s *LocalAccountStore) RemovePassword(ctx context.Context, id account.UserID) error {
	err := s.local(ctx, id).Updates(map[string]any{
		model.ColUserPasswordHash: nil, model.ColUserMustChange: false, model.ColUserPasswordChangedAt: nil,
	}).Error
	if err != nil {
		return fmt.Errorf("去掉口令: %w", err)
	}
	return nil
}

// wholeSecond 往下取整到秒; 零值 = 不知道, 存 NULL。
func wholeSecond(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	t = t.Truncate(time.Second)
	return &t
}
