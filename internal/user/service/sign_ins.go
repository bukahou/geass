package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/bukahou/akasha/pkg/idp/account"
	"github.com/bukahou/akasha/pkg/idp/localaccount"

	"github.com/bukahou/geass/internal/user/model"
	"github.com/bukahou/geass/internal/user/repository"
	"github.com/bukahou/geass/pkg/binuuid"
)

// LoginResult 一台设备登录好之后交给它的东西。
type LoginResult struct {
	// Permissions 该用户当前的权限集, 给前端【渲染】用: 决定显不显示某个入口。⛔ 不是门禁依据 —— 门禁在网关, 每次都现查 (权限不进令牌)。
	Permissions      []string
	AccessToken      string
	RefreshToken     string
	AccessExpiresAt  time.Time
	RefreshExpiresAt time.Time
	User             *model.User
	// Device 这台设备该存的新的整段凭据; 空 = 不动原来的 (第三方登录、改邮箱不发)
	Device localaccount.DeviceCredentials
}

// PasswordSet 凭验证码、链接或设定码设好口令之后的结果。
type PasswordSet struct {
	// Advice 新口令的泄露检查结论 (警告放行, 必须带给前端)
	Advice *localaccount.PasswordAdvice
	// Login 直接登录好的这台设备; nil = 没登录上 (口令已经设好了), 要用新口令登录
	Login *LoginResult
}

// SignIns 认证已经通过之后的收尾: 建会话、签令牌 (DeviceSessions), 记登录, 带上权限。
//
// ⭐ 口令登录、第三方登录 (新旧两条)、注册、找回、凭设定码设口令, 都只有这一个出口: 不管从哪条路进来, 拿到的都是同一种令牌、
// 同一套会话。调用前必须已经确认身份可信; 账号现在能不能登录由 DeviceSessions 再看一次。
type SignIns struct {
	devices *DeviceSessions
	users   repository.UserRepository
	perms   repository.PermissionRepository
	logins  *LoginRecorder
}

// NewSignIns 构造。
func NewSignIns(devices *DeviceSessions, users repository.UserRepository, perms repository.PermissionRepository, logins *LoginRecorder) (*SignIns, error) {
	if devices == nil || users == nil || perms == nil || logins == nil {
		return nil, errors.New("登录的收尾缺少建会话的、用户仓储、权限仓储或登录记录")
	}
	return &SignIns{devices: devices, users: users, perms: perms, logins: logins}, nil
}

// Start 给刚认证完的人建会话, 记一次登录。
func (s *SignIns) Start(ctx context.Context, userID account.UserID, origin repository.SessionOrigin) (*LoginResult, error) {
	uid, err := binuuid.Parse(string(userID))
	if err != nil {
		return nil, fmt.Errorf("登录的用户编号不合法: %w", err)
	}
	started, err := s.devices.Start(ctx, uid, origin, time.Time{})
	if err != nil {
		return nil, err
	}
	s.logins.RecordSuccess(ctx, uid)
	if err := s.users.UpdateLastLogin(ctx, uid); err != nil {
		// 不影响登录, 但必须留痕: 一个持续失败的非关键写入, 没有这条就完全没有症状
		slog.WarnContext(ctx, "更新最后登录时间失败", "err", err, "user_id", uid.String())
	}
	return s.resultOf(ctx, uid, started), nil
}

// Finish 本地账号的流程走完之后登录这台设备。checked 是口令登录比对的那一份口令: 从那之后口令换过的不算登录;
// nil = 口令就是这个人刚刚设的, 不比。
func (s *SignIns) Finish(ctx context.Context, step *localaccount.Step, checked *repository.CheckedPassword) (*LoginResult, error) {
	auth, err := finished(ctx, step)
	if err != nil {
		return nil, err
	}
	login, err := s.Start(ctx, auth.UserID, repository.SessionOrigin{AuthenticatedAt: auth.At, Password: checked})
	if err != nil {
		return nil, err
	}
	login.Device = step.Device
	return login, nil
}

// FinishAfterPassword 口令刚设好 (注册、找回、凭设定码) 之后登录这台设备。没登录上不算失败, 只是没有 Login:
// 口令已经设好、验证码也用掉了, 说成失败会让人拿同一个码再试一遍。
func (s *SignIns) FinishAfterPassword(ctx context.Context, step *localaccount.Step) PasswordSet {
	// ⭐ 脱离取消的 ctx: 口令已经换了, 客户端这时断开也要把这一步做完
	loginCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), credentialSettleTime)
	defer cancel()
	out := PasswordSet{Advice: step.Advice}
	login, err := s.Finish(loginCtx, step, nil)
	if err != nil {
		slog.WarnContext(ctx, "口令已经设好, 但这台设备没登录上, 要用新口令登录", "err", err)
		return out
	}
	out.Login = login
	return out
}

// credentialSettleTime 口令或邮箱已经改了之后, 给当前设备建会话最多用多久。
const credentialSettleTime = 10 * time.Second

// Restart 改口令、改邮箱之后给当前设备换一条新会话 (原来的已经全部踢掉)。不是一次登录, 不记登录记录。
// nil = 没换成: 该改的已经改了, 所以不算失败, 但要重新登录。
func (s *SignIns) Restart(ctx context.Context, userID binuuid.ID, origin repository.SessionOrigin, reissueAt time.Time) *LoginResult {
	// ⭐ 脱离取消的 ctx: 会话已经全踢掉了, 客户端这时断开也要把这一步做完
	restartCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), credentialSettleTime)
	defer cancel()
	started, err := s.devices.Start(restartCtx, userID, origin, reissueAt)
	if err != nil {
		slog.WarnContext(ctx, "已经改好, 但给当前设备换新会话失败, 要重新登录", "user_id", userID.String(), "err", err)
		return nil
	}
	return s.resultOf(restartCtx, userID, started)
}

// resultOf 带上权限。读不到权限不拦着登录: 前端少显示一个入口, 好过登不进去, 而真正的门禁在网关。
func (s *SignIns) resultOf(ctx context.Context, userID binuuid.ID, started *StartedSession) *LoginResult {
	perms, err := s.perms.ListByUserID(ctx, userID)
	if err != nil {
		slog.WarnContext(ctx, "登录时读取权限失败, 响应中权限集将为空", "err", err, "user_id", userID.String())
		perms = []string{}
	}
	return &LoginResult{
		Permissions: perms, AccessToken: started.AccessToken, RefreshToken: started.RefreshToken,
		AccessExpiresAt: started.AccessExpiresAt, RefreshExpiresAt: started.RefreshExpiresAt, User: started.User,
	}
}

// finished 取出走完的认证结果。还有待办的不算登录成功: 现在的策略不产生待办, 出现了就是配置或数据不对。
func finished(ctx context.Context, step *localaccount.Step) (*localaccount.Authentication, error) {
	if step.State == localaccount.StepDone && step.Done != nil {
		return step.Done, nil
	}
	slog.ErrorContext(ctx, "登录之后还有待办, 而现在没有做待办的页面", "state", string(step.State), "actions", step.Actions)
	return nil, localaccount.NewError(localaccount.CodeActionRequired, "登录之后还有待办")
}
