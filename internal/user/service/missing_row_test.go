package service

import (
	"context"
	"errors"
	"testing"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"

	"github.com/bukahou/geass/internal/user/model"
	"github.com/bukahou/geass/internal/user/repository"
	"github.com/bukahou/geass/pkg/binuuid"
	"github.com/bukahou/gokit/localauth"
)

var errStorageDown = errors.New("假故障: 连不上库")

// 取一行的假仓储: err 决定答案 (「没有」或「没查成」)。
type missingUsers struct {
	repository.UserRepository
	err error
}

func (r missingUsers) GetByID(context.Context, binuuid.ID) (*model.User, error) { return nil, r.err }
func (r missingUsers) ExistsByUsername(context.Context, string) (bool, error)   { return false, nil }

type missingIdentity struct {
	repository.IdentityRepository
	err     error
	created int
}

func (r *missingIdentity) GetByProviderSubject(context.Context, string, string) (*model.Identity, error) {
	return nil, r.err
}

func (r *missingIdentity) CreateFederatedUser(context.Context, *model.User, *model.Identity) error {
	r.created++
	return errStorageDown // 走到建号就够了, 不往下签发
}

type missingSettings struct {
	repository.SettingRepository
	err error
}

func (r missingSettings) FindByUserID(context.Context, binuuid.ID) (*model.Setting, bool, error) {
	return nil, false, r.err
}

type missingStats struct {
	repository.StatsRepository
	err error
}

func (r missingStats) FindByUserID(context.Context, binuuid.ID) (*model.Stats, bool, error) {
	return nil, false, r.err
}

// ⭐ ErrUserNotFound 是 gorm.ErrRecordNotFound 的一种, 文案原样给调用方看。
func Test没有这个用户_两种认法都认得(t *testing.T) {
	if !errors.Is(ErrUserNotFound, gorm.ErrRecordNotFound) || ErrUserNotFound.Error() != "用户不存在" {
		t.Fatalf("实际 %q", ErrUserNotFound)
	}
	if errors.Is(gorm.ErrRecordNotFound, ErrUserNotFound) {
		t.Fatal("别的表没查到不能被认成「用户不存在」")
	}
}

func Test基础信息_没有这个用户与没查成分得开(t *testing.T) {
	for _, want := range []error{ErrUserNotFound, errStorageDown} {
		svc := &userService{userRepo: missingUsers{err: want}}
		if u, err := svc.GetInfo(context.Background(), binuuid.ID{}); u != nil || !errors.Is(err, want) {
			t.Errorf("GetInfo 应原样返回 %v, 实际 %v %v", want, u, err)
		}
	}
}

// ⭐ 身份关联指向的用户不存在 = 数据坏了: 是错误, 但不能被认成「用户不存在」(对外会变成 404)。
func Test第三方登录_关联指向的用户不存在是内部错误(t *testing.T) {
	svc := &authService{userRepo: missingUsers{err: ErrUserNotFound}}
	if u, err := svc.loadActiveUser(context.Background(), binuuid.ID{}); err == nil || u != nil || errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("应是认不成「没有」的错误, 实际 %v %v", u, err)
	}
}

// ⭐ 只有「真的没有关联」才建号; 关联没查成时建号, 会给同一个上游身份建出第二个账号。
func Test第三方登录_关联没查成不建号(t *testing.T) {
	for _, c := range []struct {
		err     error
		created int
	}{{gorm.ErrRecordNotFound, 1}, {errStorageDown, 0}} {
		ids := &missingIdentity{err: c.err}
		svc := &authService{userRepo: missingUsers{err: ErrUserNotFound}, identityRepo: ids, admission: localauth.AdmitAll()}
		_, err := svc.LoginWithIdentity(context.Background(), FederatedLoginInput{Provider: model.ProviderAkasha, Subject: "s1", PreferredUsername: "someone"})
		if !errors.Is(err, errStorageDown) || ids.created != c.created {
			t.Errorf("关联查询返回 %v: 应建号 %d 次, 实际 %d 次 err=%v", c.err, c.created, ids.created, err)
		}
	}
}

// ⭐ 没存过偏好 / 没有统计 → 默认值; 没查成 → 错误, ⛔ 不拿默认值顶上 (用户会看到自己的设置「被重置了」)。
func Test偏好与统计_没有用默认值_没查成报错(t *testing.T) {
	ctx, id := context.Background(), binuuid.ID{}
	ok := &userService{settingRepo: missingSettings{}, statsRepo: missingStats{}}
	if s, err := ok.GetSettings(ctx, id); err != nil || s == nil || s.Language != model.DefaultSetting(id).Language {
		t.Errorf("没存过偏好应给默认值, 实际 %+v err=%v", s, err)
	}
	if s, err := ok.GetStats(ctx, id); err != nil || s == nil {
		t.Errorf("没有统计应给零值, 实际 %+v err=%v", s, err)
	}
	down := &userService{settingRepo: missingSettings{err: errStorageDown}, statsRepo: missingStats{err: errStorageDown}}
	if s, err := down.GetSettings(ctx, id); !errors.Is(err, errStorageDown) {
		t.Errorf("偏好没查成应报错, 实际 %+v err=%v", s, err)
	}
	if s, err := down.GetStats(ctx, id); !errors.Is(err, errStorageDown) {
		t.Errorf("统计没查成应报错, 实际 %+v err=%v", s, err)
	}
}

// oneSession 预查得到的那条会话。
type oneSession struct{ rec localauth.SessionRecord }

func (s oneSession) FindByHash(context.Context, []byte) (localauth.SessionRecord, bool, error) {
	return s.rec, true, nil
}

// ⭐ 用户没了 = 不能登录 / 不能续期, 是正常答案 (对外 401 / 拒绝); 没查成才是错误 (5xx)。
// 续期预查与轮换后的复查都要分得开。
func Test账号可用性_用户没了不是错误_没查成才是(t *testing.T) {
	ctx := context.Background()
	id := binuuid.ID{15: 1}
	refresh := func(users repository.UserRepository) (bool, error) {
		svc := &authService{userRepo: users, sessionLookup: oneSession{localauth.SessionRecord{ID: "1", UserID: id.String()}}}
		_, ready, err := svc.prepareRefresh(ctx, "token")
		return ready, err
	}
	recheck := func(users repository.UserRepository) (bool, error) {
		st, err := NewAccountStatusFunc(users)(ctx, id.String())
		return st.Active, err
	}
	for name, usable := range map[string]func(repository.UserRepository) (bool, error){
		"续期预查": refresh, "轮换后复查": recheck,
	} {
		if ok, err := usable(missingUsers{err: ErrUserNotFound}); ok || err != nil {
			t.Errorf("%s: 用户没了应答「不可用」而不是错误, 实际 %v %v", name, ok, err)
		}
		if ok, err := usable(missingUsers{err: errStorageDown}); ok || !errors.Is(err, errStorageDown) {
			t.Errorf("%s: 没查成应返回那个错误, 实际 %v %v", name, ok, err)
		}
	}
}

type missingByName struct {
	repository.UserRepository
	err error
}

func (r missingByName) GetByUsername(context.Context, string) (*model.User, error) { return nil, r.err }

// ⭐ 登录: 没有这个用户 → 「用户名或密码错误」(与密码错不可区分); 没查成 → 内部错误, ⛔ 不说密码错。
func Test登录_没有这个用户与没查成分得开(t *testing.T) {
	login := func(lookupErr error) error {
		guard, err := localauth.New(localauth.TrustCloudflare(), localauth.AdmitAll(), localauth.NewMemStore(), localauth.NewMemStore(), localauth.WithCost(bcrypt.MinCost))
		if err != nil {
			t.Fatal(err)
		}
		svc := &authService{userRepo: missingByName{err: lookupErr}, guard: guard, loginRepo: nopLoginRepo{}}
		_, err = svc.Login(context.Background(), LoginInput{Username: "nobody", Password: "whatever", ClientIP: "203.0.113.7"})
		return err
	}
	if err := login(ErrUserNotFound); !errors.Is(err, ErrInvalidCredentials) {
		t.Errorf("没有这个用户应答 ErrInvalidCredentials, 实际 %v", err)
	}
	if err := login(errStorageDown); err == nil || errors.Is(err, ErrInvalidCredentials) {
		t.Errorf("没查成应是内部错误, 实际 %v", err)
	}
}
