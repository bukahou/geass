package service

import (
	"context"
	"errors"
	"testing"

	"github.com/bukahou/geass/internal/user/repository"
)

// recordingSessionRepo 只记下 FillDeviceInfoIfEmpty 的调用; 其余方法不该被调到 (嵌入的 nil 接口会直接 panic)。
type recordingSessionRepo struct {
	repository.SessionRepository
	calls []struct {
		id    int64
		label string
	}
	err error
}

func (r *recordingSessionRepo) FillDeviceInfoIfEmpty(_ context.Context, id int64, label string) error {
	r.calls = append(r.calls, struct {
		id    int64
		label string
	}{id, label})
	return r.err
}

// ⭐ Test刷新补设备名: 认得出的 UA 才写, 写的是解析后的名字 (不是原始 UA); 写库失败不影响刷新。
func Test刷新补设备名(t *testing.T) {
	cases := []struct {
		name, sessionID, ua string
		wantLabel           string // 空 = 不应写库
	}{
		{"iOS", "695", "Geass/1 CFNetwork/3826.500.111 Darwin/25.0.0", "Geass iOS"},
		{"浏览器", "7", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/141.0 Safari/537.36", "Chrome · macOS"},
		{"认不出的 UA 保持空", "8", "curl/8.7.1", ""},
		{"没有 UA", "9", "", ""},
		{"会话 id 非整数", "abc", "Geass/1 CFNetwork/1 Darwin/25.0.0", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			repo := &recordingSessionRepo{}
			(&authService{sessionRepo: repo}).backfillDeviceInfo(context.Background(), c.sessionID, c.ua)
			if c.wantLabel == "" {
				if len(repo.calls) != 0 {
					t.Fatalf("不应写库, 实际写了 %+v", repo.calls)
				}
				return
			}
			if len(repo.calls) != 1 || repo.calls[0].label != c.wantLabel {
				t.Fatalf("应写入 %q 一次, 实际 %+v", c.wantLabel, repo.calls)
			}
		})
	}

	t.Run("写库失败不 panic 不返回错误", func(t *testing.T) {
		repo := &recordingSessionRepo{err: errors.New("db down")}
		(&authService{sessionRepo: repo}).backfillDeviceInfo(context.Background(), "1", "Geass/1 CFNetwork/1 Darwin/25.0.0")
		if len(repo.calls) != 1 {
			t.Fatalf("应尝试写一次, 实际 %d 次", len(repo.calls))
		}
	})
}
