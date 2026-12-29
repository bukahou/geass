package repository

import (
	"context"
	"errors"
	"fmt"
	"github.com/bukahou/geass/pkg/binuuid"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/bukahou/geass/internal/user/model"
)

// 唯一索引冲突必须能被 errors.Is(err, gorm.ErrDuplicatedKey) 认出来。
//
// 这条依赖 pkg/gormdb 里的 TranslateError —— 关掉它, 冲突就退化成一个
// 驱动特定的裸错误, 业务层认不出来, 用户会收到 500 而不是"邮箱已被注册"。
//
// 判据落在 repository 层而不是 service 层, 是因为它验证的是【驱动/GORM 配置】
// 的行为, 与业务逻辑无关。
//
//	GEASS_TEST_DB_DSN="$GEASS_USER_DB_DSN" go test ./internal/user/repository/ -run Duplicate -v

func TestDuplicateKey_IsTranslated(t *testing.T) {
	db := testDB(t)
	repo := NewUserRepository(db)

	tag := fmt.Sprintf("duptest%d", time.Now().UnixNano())
	t.Cleanup(func() { db.Exec("DELETE FROM users WHERE username LIKE ?", tag+"%") })

	mk := func(username, email string) *model.User {
		return &model.User{
			Kind: model.KindLocal, ID: binuuid.MustNew(), Username: username, PasswordHash: ptr("x"), DisplayName: "dup", Email: &email,
			Status: model.StatusActive}
	}

	if err := repo.Insert(context.Background(), mk(tag+"_a", tag+"a@example.invalid")); err != nil {
		t.Fatalf("首次插入失败: %v", err)
	}

	t.Run("username 冲突", func(t *testing.T) {
		err := repo.Insert(context.Background(), mk(tag+"_a", tag+"b@example.invalid"))
		if err == nil {
			t.Fatal("重复 username 竟然插入成功")
		}
		if !errors.Is(err, gorm.ErrDuplicatedKey) {
			t.Errorf("错误无法被识别为唯一索引冲突: %v\n"+
				"  业务层会把它当成服务端故障 → 用户收到 500 而不是「用户名已存在」\n"+
				"  检查 pkg/gormdb 的 TranslateError 是否开启", err)
		}
	})

	t.Run("email 冲突", func(t *testing.T) {
		err := repo.Insert(context.Background(), mk(tag+"_b", tag+"a@example.invalid"))
		if err == nil {
			t.Fatal("重复 email 竟然插入成功 —— uk_email 唯一索引没生效")
		}
		if !errors.Is(err, gorm.ErrDuplicatedKey) {
			t.Errorf("错误无法被识别为唯一索引冲突: %v", err)
		}
	})
}

func ptr[T any](v T) *T { return &v }
