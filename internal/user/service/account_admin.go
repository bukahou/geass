package service

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/bukahou/akasha/pkg/idp/account"
	"github.com/bukahou/akasha/pkg/idp/localaccount"

	"github.com/bukahou/geass/internal/user/model"
	"github.com/bukahou/geass/internal/user/repository"
	"github.com/bukahou/geass/pkg/binuuid"
	"github.com/bukahou/geass/pkg/cache"
	"github.com/bukahou/geass/pkg/permission"
	"github.com/bukahou/gokit/localauth"
)

// AccountAdminService 管理员对账号做的事: 看账号、授权、封禁、让设备退出、看登录记录、解锁。
// 每个方法都先确认 caller 是管理员 (ErrNotAdmin); 改到的都在同一个事务里记进操作记录, 没有变化的不记。
type AccountAdminService interface {
	ListAccounts(ctx context.Context, caller binuuid.ID, filter repository.AccountFilter, page int32) (AccountPage, error)
	GetAccount(ctx context.Context, caller, target binuuid.ID, currentSessionID string) (AccountDetail, error)
	FindAccount(ctx context.Context, caller binuuid.ID, name string) (binuuid.ID, error)

	GrantPermission(ctx context.Context, caller Operator, target binuuid.ID, perm string) error
	RevokePermission(ctx context.Context, caller, target binuuid.ID, perm string) error
	SetStatus(ctx context.Context, caller, target binuuid.ID, status string) error
	RevokeDevice(ctx context.Context, caller, target binuuid.ID, sessionID int64, currentSessionID string) error
	RevokeDevices(ctx context.Context, caller, target binuuid.ID) (DevicesRevoked, error)

	// 建号与发设定码 (account_setup.go): 动手的人还要最近认证过
	CreateAccount(ctx context.Context, caller Operator, input NewAccount) (AccountCreated, error)
	IssueSetupCode(ctx context.Context, caller Operator, target binuuid.ID, suspectedCompromise bool) (SetupCodeIssued, error)

	ListLoginAttempts(ctx context.Context, caller binuuid.ID, filter repository.LoginFilter, page int32) (LoginAttemptPage, error)
	ListLockouts(ctx context.Context, caller binuuid.ID) (Lockouts, error)
	ReleaseAccountLockout(ctx context.Context, caller, target binuuid.ID) (released bool, err error)
	ReleaseAddressLockout(ctx context.Context, caller binuuid.ID, ip string) (released bool, err error)

	// AccessMinutes 已经发出去的访问令牌最多还能用几分钟。
	AccessMinutes() int32
}

// ErrDeviceNotFound 不是这个账号登录中的设备: 编号不对、别人的、或已经退出了。
var ErrDeviceNotFound = errors.New("这台设备已经不在登录中了")

// AccountAdminConfig 是 AccountAdminService 的依赖与运行时参数。
type AccountAdminConfig struct {
	Repo          *repository.AccountAdminRepository
	Users         repository.UserRepository
	Sessions      *localauth.SessionGuard
	Permissions   repository.PermissionRepository
	PermCache     cache.Cache // nil = 不缓存
	AccessTTL     time.Duration
	LoginsKeptFor time.Duration // 登录记录保留多久

	// Kernel 身份内核的管理面: 踢会话并推吊销纪元 (两种账号都能用), 解锁账号, 建号与发设定码
	Kernel KernelAdmin
	// Recent 动手的人最近认证过没有
	Recent *RecentAuth
	// Counters 登录失败计数的存储, 与登录用的是同一个 (解锁来源直接清它); LockRules 判「算不算锁着」, 与登录用的是同一份
	Counters  localaccount.CounterStore
	LockRules localaccount.ThrottleRules
	// RevokesAccess 启用了吊销纪元: 踢掉的人手里的访问令牌立刻失效; false = 要等到期
	RevokesAccess bool
}

// KernelAdmin 用到的身份内核的管理面 (localaccount.AdminOperations 满足)。
type KernelAdmin interface {
	RevokeSessions(ctx context.Context, userID account.UserID, reason string) (int, error)
	Unlock(ctx context.Context, id localaccount.Identifier) error
	CreateAccount(ctx context.Context, req localaccount.AdminCreate) (account.UserID, error)
	IssueSetupCode(ctx context.Context, req localaccount.SetupRequest) (*localaccount.SetupCode, error)
}

type accountAdmin struct {
	*permissionCache
	cfg AccountAdminConfig
	now func() time.Time
}

func NewAccountAdminService(cfg AccountAdminConfig) (AccountAdminService, error) {
	if cfg.Repo == nil || cfg.Users == nil || cfg.Sessions == nil || cfg.Permissions == nil || cfg.Kernel == nil || cfg.Recent == nil || cfg.Counters == nil || cfg.LockRules.Threshold == 0 {
		return nil, errors.New("账号管理缺少依赖")
	}
	if cfg.AccessTTL <= 0 || cfg.LoginsKeptFor <= 0 {
		return nil, errors.New("账号管理缺少访问令牌时长或登录记录的保留期")
	}
	return &accountAdmin{permissionCache: &permissionCache{repo: cfg.Permissions, cache: cfg.PermCache}, cfg: cfg, now: time.Now}, nil
}

// AccountPageSize 账号列表每页几个。
const AccountPageSize = 50

// listedPermissions 后台列出来、能给能收的权限, 按显示次序。「内容管理」没有任何地方在用, 不列。
var listedPermissions = []struct{ value, description string }{
	{permission.ContentAdult, "能看私密空间的作品"},
	{permission.UserManage, "能进后台，能改所有人的权限"},
}

// shownPermissions 列表里显示的权限: 能给的几项, 加上全部权限。
func shownPermissions() []string {
	out := []string{permission.All}
	for _, p := range listedPermissions {
		out = append(out, p.value)
	}
	return out
}

// Account 账号列表的一行。
type Account struct {
	repository.AccountRow
	Self bool
	// ProviderName 第三方账号经哪家登录, 可以直接显示; 本站账号为空
	ProviderName string
	Permissions  []string // 只含 shownPermissions
	Devices      int32
	// SetupCodeNote 不能给它发设定码时, 为什么; 空 = 能发
	SetupCodeNote string
}

// AccountPage 一页账号。
type AccountPage struct {
	Accounts  []Account
	Counts    repository.AccountCounts
	Total     int64
	PageCount int32
}

// PermissionSwitch 一项能给能收的权限。
type PermissionSwitch struct {
	Permission, Label, Description string
	Granted, Editable              bool
}

// StatusAction 现在能对账号状态做什么。
type StatusAction int

const (
	StatusFixed StatusAction = iota // 不能改
	StatusBan
	StatusUnban
)

// AccountDetail 一个账号的侧板。
type AccountDetail struct {
	Account
	Switches      []PermissionSwitch
	ProtectedNote string // 有哪一项不能改时, 为什么
	StatusAction  StatusAction
	DeviceList    []localauth.SessionRecord
	CurrentDevice string // 正在用的这一台的会话编号 (只有看自己时有)
	CanRevokeAll  bool
	RevokesAtOnce bool
}

// DevicesRevoked 全部退出的结果。
type DevicesRevoked struct {
	Count int32
	// AtOnce 已经发出去的访问令牌也失效了; false = 要等它们到期 (最多 AccessMinutes)
	AtOnce bool
}

func (s *accountAdmin) AccessMinutes() int32 {
	return int32((s.cfg.AccessTTL + time.Minute - 1) / time.Minute)
}

// pageOf 第几页对应的偏移; 小于 1 按 1。
func pageOf(page int32, size int) (offset int) { return (max(int(page), 1) - 1) * size }

// pageCount 一共几页, 至少 1。
func pageCount(total int64, size int) int32 {
	return int32(max((total+int64(size)-1)/int64(size), 1))
}

func (s *accountAdmin) ListAccounts(ctx context.Context, caller binuuid.ID, filter repository.AccountFilter, page int32) (AccountPage, error) {
	if err := s.requireAdmin(ctx, caller); err != nil {
		return AccountPage{}, err
	}
	counts, err := s.cfg.Repo.CountAccounts(ctx, shownPermissions())
	if err != nil {
		return AccountPage{}, err
	}
	total := map[repository.AccountFilter]int64{
		repository.AccountsAll: counts.All, repository.AccountsPrivileged: counts.Privileged, repository.AccountsBlocked: counts.Blocked,
	}[filter]
	rows, err := s.cfg.Repo.ListAccounts(ctx, filter, shownPermissions(), pageOf(page, AccountPageSize), AccountPageSize)
	if err != nil {
		return AccountPage{}, err
	}
	accounts, err := s.describe(ctx, caller, rows)
	if err != nil {
		return AccountPage{}, err
	}
	return AccountPage{Accounts: accounts, Counts: counts, Total: total, PageCount: pageCount(total, AccountPageSize)}, nil
}

// describe 补上权限与设备数。
func (s *accountAdmin) describe(ctx context.Context, caller binuuid.ID, rows []repository.AccountRow) ([]Account, error) {
	ids := make([]binuuid.ID, len(rows))
	for i, row := range rows {
		ids[i] = row.ID
	}
	perms, err := s.repo.ListByUserIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	devices, err := s.cfg.Repo.CountDevices(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make([]Account, len(rows))
	for i, row := range rows {
		held := permission.NewSet(perms[row.ID.String()])
		var shown []string
		for _, p := range shownPermissions() {
			if _, ok := held[p]; ok {
				shown = append(shown, p)
			}
		}
		out[i] = Account{AccountRow: row, Self: row.ID == caller, Permissions: shown, Devices: devices[row.ID.String()]}
		if row.Kind == model.KindThirdParty {
			out[i].ProviderName = providerName(row.Provider)
		}
		out[i].SetupCodeNote = setupCodeNote(out[i])
	}
	return out, nil
}

func (s *accountAdmin) GetAccount(ctx context.Context, caller, target binuuid.ID, currentSessionID string) (AccountDetail, error) {
	if err := s.requireAdmin(ctx, caller); err != nil {
		return AccountDetail{}, err
	}
	row, err := s.cfg.Repo.GetAccount(ctx, target)
	if err != nil {
		return AccountDetail{}, err
	}
	if row == nil {
		return AccountDetail{}, ErrUserNotFound
	}
	accounts, err := s.describe(ctx, caller, []repository.AccountRow{*row})
	if err != nil {
		return AccountDetail{}, err
	}
	devices, err := s.cfg.Sessions.List(ctx, target.String())
	if err != nil {
		return AccountDetail{}, err
	}
	out := AccountDetail{Account: accounts[0], DeviceList: devices, CanRevokeAll: target != caller, RevokesAtOnce: s.cfg.RevokesAccess}
	held := permission.NewSet(out.Permissions)
	locked := protectPermissions(out.Self, held)
	for _, p := range listedPermissions {
		out.Switches = append(out.Switches, PermissionSwitch{
			Permission: p.value, Label: permission.Label(p.value), Description: p.description, Granted: held.Has(p.value), Editable: locked == nil,
		})
	}
	to, action := model.StatusBanned, StatusBan
	if !out.Status.CanLogin() {
		to, action = model.StatusActive, StatusUnban
	}
	if blocked := protectStatus(out.Self, held, to); blocked != nil {
		out.ProtectedNote = blocked.Error()
	} else {
		out.StatusAction = action
	}
	for _, d := range devices {
		if out.Self && d.ID == currentSessionID {
			out.CurrentDevice = d.ID
		}
	}
	return out, nil
}

// maxNameLength 比用户名与显示名的列宽都长的, 不可能有这个人。
const maxNameLength = 128

// FindAccount 用户名或显示名与 name 完全相同的账号; 没有, 或显示名有几个人重复, 给零值。
func (s *accountAdmin) FindAccount(ctx context.Context, caller binuuid.ID, name string) (binuuid.ID, error) {
	if err := s.requireAdmin(ctx, caller); err != nil {
		return binuuid.Nil, err
	}
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > maxNameLength {
		return binuuid.Nil, nil
	}
	ids, err := s.cfg.Repo.FindAccounts(ctx, name)
	if err != nil || len(ids) != 1 {
		return binuuid.Nil, err
	}
	return ids[0], nil
}
