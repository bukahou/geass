package service

import (
	"reflect"
	"testing"
	"time"

	"github.com/bukahou/akasha/pkg/idp/localaccount"
	"github.com/bukahou/gokit/localauth"

	"github.com/bukahou/geass/internal/user/repository"
)

// 缺任何一样都不予构造: 没有哪一样有安全的隐含默认值, 而缺了的症状往往是「看起来一切正常」
// (缺会话守卫 = 没有轮换与重放检测, 缺准入 = 谁都能建号)。⭐ 装配时才是有人在想这件事的唯一时刻。
func TestNewAuthService_缺一样都不予构造(t *testing.T) {
	users := &refreshUsers{}
	tokens := newTestTokens(t, stubAuthClient{}, nil)
	guard, err := localauth.NewSessionGuard(localauth.NewSessionMemStore(), NewAccountStatusFunc(users), time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	devices := testDevices(t, guard, users, tokens)
	full := AuthServiceConfig{
		Local: &localaccount.Accounts{}, Users: users, Devices: devices, Tokens: tokens,
		SignIns:  testSignIns(t, devices, users, nopPermRepo{}, NewLoginRecorder(nopLoginRepo{}, users)),
		Sessions: guard, SessionLookup: localauth.NewSessionMemStore(), SessionRepo: repository.NewSessionRepository(nil),
		Identities: repository.NewIdentityRepository(nil), Admission: localaccount.AdmitNone(),
	}
	if svc, err := NewAuthService(full); err != nil || svc == nil {
		t.Fatalf("都给了应能构造: %v", err)
	}
	fields := reflect.TypeFor[AuthServiceConfig]()
	for i := range fields.NumField() {
		cfg := full
		reflect.ValueOf(&cfg).Elem().Field(i).SetZero()
		if svc, err := NewAuthService(cfg); err == nil || svc != nil {
			t.Errorf("缺 %s 时构造成功了", fields.Field(i).Name)
		}
	}
}
