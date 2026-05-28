// mapper.go: account BFF 防腐层 (user 服务 proto → 对外 auth DTO)。
package account

import (
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	userv1 "github.com/bukahou/geass-go/gen/user/v1"
	api "github.com/bukahou/geass-go/gen/openapi"
)

func ptr[T any](v T) *T { return &v }

func timePtr(ts *timestamppb.Timestamp) *time.Time {
	if ts == nil {
		return nil
	}
	t := ts.AsTime()
	return &t
}

func toAuthUserDTO(u *userv1.User) api.AuthUser {
	if u == nil {
		return api.AuthUser{}
	}
	return api.AuthUser{
		Id:            u.Id,
		Username:      u.Username,
		Role:          u.Role,
		Name:          ptr(u.Name),
		Email:         ptr(u.Email),
		AvatarUrl:     ptr(u.AvatarUrl),
		Status:        ptr(u.Status),
		EmailVerified: ptr(u.EmailVerified),
		CreatedAt:     timePtr(u.CreatedAt),
	}
}

func toAuthResultDTO(r *userv1.LoginResponse) api.AuthResult {
	if r == nil {
		return api.AuthResult{}
	}
	return api.AuthResult{
		AccessToken:      r.AccessToken,
		RefreshToken:     r.RefreshToken,
		AccessExpiresAt:  timePtr(r.AccessExpiresAt),
		RefreshExpiresAt: timePtr(r.RefreshExpiresAt),
		User:             toAuthUserDTO(r.User),
	}
}

func toRefreshResultDTO(r *userv1.RefreshResponse) api.RefreshResult {
	if r == nil {
		return api.RefreshResult{}
	}
	return api.RefreshResult{
		AccessToken:     r.AccessToken,
		AccessExpiresAt: timePtr(r.AccessExpiresAt),
	}
}
