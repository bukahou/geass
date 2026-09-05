// register_service.go: 注册流程 (发码 → 校验 → 建号) 及其并发冲突翻译。
//
// 从 auth_service.go 拆出。顺带修正一处错位: translateRegisterConflict 原先排在
// "============ Logout ============" 分节标题之下, 但它是注册流程的 helper。
// 同包同接收者 (*authService), 拆分不改变任何行为。
package service

import (
	"context"
	"errors"
	"fmt"
	"github.com/bukahou/geass-v3/pkg/binuuid"
	"time"

	"github.com/bukahou/geass-v3/internal/user/mailer"
	"github.com/bukahou/geass-v3/internal/user/model"
	"github.com/bukahou/geass-v3/internal/user/password"
	"github.com/bukahou/geass-v3/internal/user/verification"
	"github.com/bukahou/geass-v3/pkg/localauth"
	"gorm.io/gorm"
)

// ============ SendRegisterCode ============

// SendRegisterCode 发注册验证码: fail-fast 查 username + email 重复 → 生成 6 位码
// → 存内存 (key=email, 10min) → 发邮件。用户还不存在, 故 UserID=0。
func (s *authService) SendRegisterCode(ctx context.Context, input SendRegisterCodeInput) error {
	// 1. fail-fast 查重 (用户名 + 邮箱都过才发码, 避免用户收码填完才发现被占)
	if exists, err := s.userRepo.ExistsByUsername(ctx, input.Username); err != nil {
		return err
	} else if exists {
		return ErrUsernameTaken
	}
	if exists, err := s.userRepo.ExistsByEmail(ctx, input.Email); err != nil {
		return err
	} else if exists {
		return ErrEmailTaken
	}

	// 2. 生成 6 位数字验证码
	code, err := verification.GenerateCode()
	if err != nil {
		return err
	}

	// 3. 存内存 (key=email, 一邮箱一活跃码, 重发覆盖)
	data := verification.Data{
		Email:    input.Email,
		Code:     code,
		Purpose:  verification.PurposeRegister,
		IssuedAt: time.Now(),
	}
	if err := s.verifStore.Set(ctx, input.Email, data, s.cfg.RegisterCodeTTL); err != nil {
		return err
	}

	// 4. 发邮件 (noop mailer 会打印到控制台)
	subject, body, err := mailer.RenderRegisterCode(mailer.TemplateData{
		Username: input.Username,
		Code:     code,
	})
	if err != nil {
		return err
	}
	return s.mailer.Send(ctx, input.Email, subject, body)
}

// ============ Register ============

func (s *authService) Register(ctx context.Context, input RegisterInput) (*model.User, error) {
	// 0. 准入 —— ⛔ 必须在一切之前。
	//
	// 放最前有两个理由: 被拒的请求不该碰数据库; 也不该从"用户名已存在"
	// 这类回答里读出任何东西 —— 一个不被允许注册的人, 连"这个用户名有没有被占"
	// 都不该能问。
	if err := s.admission.Admit(ctx, localauth.AdmitRequest{Email: input.Email}); err != nil {
		return nil, err
	}

	// 1. 查重 (再查一遍, 防两步之间被抢注的竞态)
	if exists, err := s.userRepo.ExistsByUsername(ctx, input.Username); err != nil {
		return nil, err
	} else if exists {
		return nil, ErrUsernameTaken
	}
	if exists, err := s.userRepo.ExistsByEmail(ctx, input.Email); err != nil {
		return nil, err
	} else if exists {
		return nil, ErrEmailTaken
	}

	// 2. 校验验证码 (key=email, 比对 Code, 确认是注册用途)
	stored, err := s.verifStore.Get(ctx, input.Email)
	if errors.Is(err, verification.ErrNotFound) {
		return nil, ErrInvalidCode
	}
	if err != nil {
		return nil, err
	}
	if stored.Purpose != verification.PurposeRegister || stored.Code != input.Code {
		return nil, ErrInvalidCode
	}

	// 3. BCrypt 哈希
	hashed, err := password.Hash(input.Password)
	if err != nil {
		return nil, err
	}

	// 4. 默认 nickname = username
	name := input.Nickname
	if name == "" {
		name = input.Username
	}

	// 5. Insert (验证码已证明邮箱归属 → email_verified=true)
	newID, err := binuuid.New()
	if err != nil {
		return nil, fmt.Errorf("生成用户 ID 失败: %w", err)
	}
	user := &model.User{
		ID:           newID,
		Username:     input.Username,
		PasswordHash: &hashed,
		DisplayName:  name,
		Email:        &input.Email,
		// ⚠️ Status 必须显式设。零值是 StatusInactive ——
		// 那是【刻意的】(见 model.Status 的注释), 但也意味着漏设 = 新用户登不进去。
		Status:        model.StatusActive,
		EmailVerified: true,
		// ⭐ ⛔ 不授予任何权限 —— 空权限集是普通注册用户的正确状态。
		// 收藏/历史只要求「有 user_id」, 它们不是权限 (§22.4)。
	}
	if err := s.userRepo.Insert(ctx, user); err != nil {
		return nil, s.translateRegisterConflict(ctx, input, err)
	}

	// 6. 验证码用完即删 (防重放)
	_ = s.verifStore.Delete(ctx, input.Email)
	return user, nil
}

// translateRegisterConflict 把"撞唯一索引"翻译成正确的业务错误。
//
// # 为什么需要它
//
// 注册是"先查重, 后插入", 两步之间存在窗口: 两个请求同时注册同一个用户名或
// 邮箱时, 都会查到"不存在", 然后一起插。数据库的唯一索引会拒绝后到的那个 ——
// 这是对的, 它保证了不产生脏数据。
//
// 但如果把这个错误原样上抛, api 层认不出它, 用户会收到【500 服务器错误】。
// 而事实是"这个邮箱刚被人抢注了", 那应该是 400。一次正常的并发撞车被报成
// 服务故障, 既误导用户也误导排查的人。
//
// # 为什么靠重查而不是解析错误
//
// 唯一索引冲突只告诉我们"撞了", 不告诉我们撞的是 username 还是 email。
// 可以去解析错误信息里的索引名, 但那是字符串匹配, 随 MySQL/TiDB 版本与索引
// 改名漂移。重查是问数据库"现在事实如何" —— 事实比错误码可靠。
//
// 重查【必然能查到】而不是碰运气: 撞唯一索引的一方会被数据库阻塞到先来者
// 提交或回滚为止, 所以拿到冲突错误的那一刻, 赢家的行已经提交完毕。
//
// 非唯一索引冲突的错误原样返回 —— 那才是真的服务端故障。
func (s *authService) translateRegisterConflict(ctx context.Context, input RegisterInput, err error) error {
	if !errors.Is(err, gorm.ErrDuplicatedKey) {
		return err
	}
	if taken, qerr := s.userRepo.ExistsByUsername(ctx, input.Username); qerr == nil && taken {
		return ErrUsernameTaken
	}
	if taken, qerr := s.userRepo.ExistsByEmail(ctx, input.Email); qerr == nil && taken {
		return ErrEmailTaken
	}
	// 撞了唯一索引却查不出是哪个 —— 说明有第三个我们不知道的唯一约束,
	// 或者赢家在这两次查询之间被删了。原样上抛比编一个错误答案好。
	return err
}
