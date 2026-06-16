package auth

import (
	"net/http"

	"github.com/bukahou/geass-v3/gen/auth/v1/authv1connect"
	"github.com/bukahou/geass-v3/internal/auth/jwt"
)

// Register 装配 auth 服务 (codec → service → API) 并注册到 mux。
//
// 跟 media / history / favorite 的 Register 不同, auth 不需要 db / mediaClient,
// 因为 auth 是无状态 Token Factory。
func Register(mux *http.ServeMux, codec *jwt.Codec) {
	svc := NewService(codec)
	api := NewAPI(svc)

	path, handler := authv1connect.NewAuthServiceHandler(api)
	mux.Handle(path, handler)
}
