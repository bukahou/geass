package identitykernel

import (
	"context"
	"log/slog"

	"github.com/bukahou/akasha/pkg/idp/audit"
	"github.com/bukahou/akasha/pkg/idp/localaccount"

	"github.com/bukahou/geass/internal/user/service"
)

// FailureRecorder 写失败的登录记录 (service.LoginRecorder 满足)。会被并发调用, 必须马上返回。
type FailureRecorder interface {
	RecordFailure(ctx context.Context, userID string, failure service.LoginFailure)
}

// ObserveLocalAccounts 本地账号入口的事件: 写日志, 登录没成功的另写一条登录记录。
func ObserveLocalAccounts(failures FailureRecorder) audit.Observer {
	return func(ctx context.Context, e audit.Event) {
		logEvent(ctx, e)
		if failure, ok := loginFailureOf(e); ok {
			failures.RecordFailure(ctx, string(e.UserID), failure)
		}
	}
}

// reasonReverify 已登录的人再交一次口令 (改口令、近期认证) 时, 内核的登录类事件带的原因。它不是一次登录。
const reasonReverify = "reverify"

// loginFailureOf 这个事件是不是一次没成功的登录。
func loginFailureOf(e audit.Event) (service.LoginFailure, bool) {
	if e.UserID == "" || e.Reason == reasonReverify {
		return 0, false
	}
	switch e.Kind {
	case audit.LoginDenied:
		if e.Reason == string(localaccount.CodeAccountDisabled) {
			return service.LoginAccountUnusable, true
		}
		return service.LoginWrongPassword, true
	case audit.LoginLocked:
		return service.LoginAccountLocked, true
	case audit.LoginIPBlocked:
		return service.LoginSourceBlocked, true
	default:
		return 0, false
	}
}

// logEvent 把内核的事件写进日志。告警与统计认 event 字段, ⛔ 不认 msg。
//
// ⛔ Attempted (提交上来的登录名) 不记: 常有人把口令误填进登录名那一格。事件里没有令牌、验证码与稳定键 (内核的约定)。
// 会被并发调用, 且多半在处理请求的途中同步调用 —— 只写日志, 不做别的。
func logEvent(ctx context.Context, e audit.Event) {
	attrs := []any{"event", string(e.Kind)}
	for _, field := range []struct{ name, value string }{
		{"provider", e.Provider}, {"reason", e.Reason}, {"user_id", string(e.UserID)}, {"actor", string(e.Actor)},
		{"method", e.Method}, {"source", e.Source}, {"dimension", e.Dimension}, {"detail", e.Detail},
	} {
		if field.value != "" {
			attrs = append(attrs, field.name, field.value)
		}
	}
	if e.Count != 0 {
		attrs = append(attrs, "count", e.Count)
	}
	if e.Kind == audit.UpstreamSignedIn {
		attrs = append(attrs, "created", e.Created)
	}
	note := noteOf(e.Kind)
	slog.Log(ctx, note.level, note.message, attrs...)
}

type eventNote struct {
	level   slog.Level
	message string
}

// noteOf 没专门写说法的种类 (内核以后新加的) 按 INFO 照样记, ⛔ 不漏。
func noteOf(kind audit.Kind) eventNote {
	if note, ok := eventNotes[kind]; ok {
		return note
	}
	return eventNote{slog.LevelInfo, "身份内核事件"}
}

// eventNotes 每种事件的日志级别与说法。
//
// ⛔ 级别不能只看 Kind.Degraded(): 那只说「某道防护此刻没有生效」。信没发出去、口令改了会话没踢掉、口令校验排队超时
// 都不算降级, 却都要有人看。ERROR 只给要人介入的; 用户输错是正常业务, 记 INFO。
//
// 用不到的几类不在这里 (只有别的入口或第二因素才发): consent.*、token.*、second_factor.*、recovery_codes.*、passkey.*。
var eventNotes = map[audit.Kind]eventNote{
	// 第三方登录
	audit.UpstreamSignedIn:       {slog.LevelInfo, "第三方登录成功"},
	audit.UpstreamFailed:         {slog.LevelInfo, "第三方登录没有成功"},
	audit.BackgroundTaskPanicked: {slog.LevelWarn, "身份内核的后台任务 panic, 已重启"},

	// 登录
	audit.LoginAllowed:                 {slog.LevelDebug, "口令登录成功"},
	audit.LoginDenied:                  {slog.LevelInfo, "登录凭据失败"},
	audit.LoginLocked:                  {slog.LevelInfo, "登录被账号锁定拦下"},
	audit.LoginIPBlocked:               {slog.LevelInfo, "登录被来源锁定拦下"},
	audit.LoginIPSourceUnavailable:     {slog.LevelWarn, "认不出请求来源, 这次没有按来源计数"},
	audit.LoginIPStoreUnavailable:      {slog.LevelWarn, "来源的计数存储不可用, 这次没有按来源计数"},
	audit.LoginAccountStoreUnavailable: {slog.LevelWarn, "账号的计数存储不可用, 这次没有按账号计数"},
	audit.SignInActionRequired:         {slog.LevelInfo, "登录之后还有待办"},
	audit.StepUpCompleted:              {slog.LevelInfo, "再认证完成"},
	audit.FlowExhausted:                {slog.LevelInfo, "一条流程失败次数太多, 已作废"},
	audit.ChallengeFailed:              {slog.LevelInfo, "人机验证没通过"},
	audit.ChallengeUnavailable:         {slog.LevelWarn, "人机验证服务不可用"},

	// 会话与吊销
	audit.SessionReplayDetected:             {slog.LevelWarn, "检测到用过的 refresh token 又来续期, 已吊销该用户全部会话"},
	audit.SessionRefreshRejected:            {slog.LevelDebug, "续期被拒 (不是重放)"},
	audit.SessionAccountInactive:            {slog.LevelInfo, "续期时账号已不能登录"},
	audit.SessionRevoked:                    {slog.LevelInfo, "会话已吊销"},
	audit.SessionsRevokedEveryone:           {slog.LevelInfo, "已登出所有人"},
	audit.SessionReuseGrace:                 {slog.LevelInfo, "刚换下的 refresh token 在宽限内又来续期"},
	audit.SessionRevocationCheckUnavailable: {slog.LevelWarn, "吊销纪元查询不可用, 已放行"},
	audit.SessionRevocationWriteFailed:      {slog.LevelWarn, "吊销纪元没写进去, 已签发的访问令牌要等到期才失效"},

	// 口令
	audit.PasswordChanged:                 {slog.LevelInfo, "口令已更改, 旧会话已吊销"},
	audit.PasswordInitialized:             {slog.LevelInfo, "账号首次设置口令"},
	audit.PasswordReset:                   {slog.LevelInfo, "凭验证码重设了口令, 旧会话已吊销"},
	audit.PasswordRemoved:                 {slog.LevelInfo, "口令已去掉"},
	audit.PasswordRevokeFailed:            {slog.LevelError, "口令已更改, 但旧会话没有吊销掉, 它们仍然有效"},
	audit.PasswordBreached:                {slog.LevelInfo, "新口令出现在已知泄露集合中, 已警告并放行"},
	audit.PasswordBreachCheckUnavailable:  {slog.LevelWarn, "泄露口令检查不可用, 已放行"},
	audit.PasswordRehashed:                {slog.LevelInfo, "旧的口令哈希已升级"},
	audit.PasswordRehashFailed:            {slog.LevelWarn, "旧的口令哈希没升级成, 下次登录再试"},
	audit.PasswordHashBusy:                {slog.LevelWarn, "口令校验排队超时, 可能有人在刷登录"},
	audit.PasswordLegacyCostAboveTarget:   {slog.LevelWarn, "存着的口令哈希强度高于补齐的目标, 耗时会看出账号存在"},
	audit.PasswordStoredParamsRejected:    {slog.LevelWarn, "存着的口令哈希参数过大, 按认不出处理, 只能走找回"},
	audit.PasswordStaleCredentialRejected: {slog.LevelInfo, "口令换过之后拿着之前的凭证来, 已拒绝"},

	// 验证码与发信
	audit.VerificationThrottled:           {slog.LevelInfo, "发验证码被限量"},
	audit.VerificationThrottleUnavailable: {slog.LevelWarn, "发验证码的限量计数不可用, 已放行"},
	audit.VerificationIPUnavailable:       {slog.LevelWarn, "认不出请求来源, 发验证码只按地址限量"},
	audit.VerificationSendFailed:          {slog.LevelWarn, "验证码的信没发出去"},
	audit.VerificationCodeMismatch:        {slog.LevelDebug, "验证码不对"},
	audit.VerificationExhausted:           {slog.LevelInfo, "验证码试的次数用完, 已作废"},
	audit.VerificationConsumeFailed:       {slog.LevelWarn, "验证码核对通过却没认领到, 已按无效拒绝"},
	audit.EmailNotifyFailed:               {slog.LevelWarn, "一封通知没发出去"},
	audit.NotifySkipped:                   {slog.LevelInfo, "该发的通知没有地址可发"},

	// 账号
	audit.AccountRegistered:      {slog.LevelInfo, "新账号已注册"},
	audit.AccountCreatedByAdmin:  {slog.LevelInfo, "管理员建了账号"},
	audit.AccountBootstrapped:    {slog.LevelInfo, "启动时建了管理员"},
	audit.AccountUnlocked:        {slog.LevelInfo, "管理员解开了一个账号的登录锁定"},
	audit.AccountDeletionStarted: {slog.LevelInfo, "注销开始"},
	audit.AccountDeleted:         {slog.LevelInfo, "注销完成"},
	audit.AccountDeletionFailed:  {slog.LevelError, "注销在某一步失败, 要再做一次"},
	audit.EmailChanged:           {slog.LevelInfo, "邮箱已更改, 旧会话已吊销"},
	audit.UsernameChanged:        {slog.LevelInfo, "用户名已更改"},
	audit.ProfileUpdated:         {slog.LevelInfo, "资料已更改"},
	audit.RecoveryAddressChanged: {slog.LevelWarn, "找回完成时邮箱已经换过, 已拒绝"},
	audit.RecoveryLinkInvalid:    {slog.LevelWarn, "找回链接拼得不对, 信里只放了验证码"},
	audit.SetupCodeIssued:        {slog.LevelInfo, "管理员发了设定码"},
	audit.SetupCodeAccepted:      {slog.LevelInfo, "凭设定码设了口令"},
	audit.StoreEvicted:           {slog.LevelWarn, "内存里的计数满了, 淘汰了一些"},
}
