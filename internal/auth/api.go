package auth

import (
	"context"
	"errors"
	"time"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/timestamppb"

	authv1 "github.com/bukahou/geass/gen/auth/v1"
	"github.com/bukahou/geass/gen/auth/v1/authv1connect"
	"github.com/bukahou/geass/internal/auth/jwt"
	"github.com/bukahou/geass/pkg/accessclaims"
	"github.com/bukahou/geass/pkg/rpcerror"
)

// API 是 AuthService 的 gRPC handler 层。
//
// 错误映射:
//   - jwt.ErrInvalidToken → CodeUnauthenticated (401) + detail VerifyFailure{REASON_INVALID}
//   - jwt.ErrExpiredToken → CodeUnauthenticated (401) + detail VerifyFailure{REASON_EXPIRED}
//   - 签发内容缺必填项 / 没给有效期 / claims 转 proto.Struct 失败 → CodeInvalidArgument (400)
//   - 其他 → CodeInternal (500; 请求已取消 / 超时另分, 见 pkg/rpcerror)
type API struct {
	svc Service
}

func NewAPI(svc Service) *API {
	return &API{svc: svc}
}

// 编译期断言。
var _ authv1connect.AuthServiceHandler = (*API)(nil)

func (a *API) Sign(ctx context.Context, req *connect.Request[authv1.SignRequest]) (*connect.Response[authv1.SignResponse], error) {
	claims := accessclaims.Pick(req.Msg.GetAccessClaims(), req.Msg.GetClaims())
	if err := accessclaims.Validate(claims); err != nil {
		return nil, invalidArg(err)
	}
	ttl := time.Duration(req.Msg.GetTtlSeconds()) * time.Second
	if ttl <= 0 {
		return nil, invalidArg(errors.New("必须给出 access token 的有效期 (ttl_seconds 大于 0)"))
	}

	result, err := a.svc.Sign(ctx, accessclaims.ToJWT(claims), ttl)
	if err != nil {
		return nil, internalErr(ctx, err)
	}

	claimsProto, err := claimsToProto(result.Claims)
	if err != nil {
		return nil, invalidArg(err)
	}

	resp := connect.NewResponse(&authv1.SignResponse{
		Token:     result.Token,
		IssuedAt:  timestamppb.New(result.IssuedAt),
		ExpiresAt: timestamppb.New(result.ExpiresAt),
		Claims:    claimsProto,
	})
	return resp, nil
}

func (a *API) Verify(ctx context.Context, req *connect.Request[authv1.VerifyRequest]) (*connect.Response[authv1.VerifyResponse], error) {
	result, err := a.svc.Verify(ctx, req.Msg.GetToken())
	if errors.Is(err, jwt.ErrExpiredToken) {
		return nil, verifyFailure(err, authv1.VerifyFailure_REASON_EXPIRED)
	}
	if errors.Is(err, jwt.ErrInvalidToken) {
		return nil, verifyFailure(err, authv1.VerifyFailure_REASON_INVALID)
	}
	if err != nil {
		return nil, internalErr(ctx, err)
	}

	claimsProto, err := claimsToProto(result.Claims)
	if err != nil {
		return nil, invalidArg(err)
	}

	resp := connect.NewResponse(&authv1.VerifyResponse{
		Claims:       claimsProto,
		IssuedAt:     timestampOrNil(result.IssuedAt),
		ExpiresAt:    timestampOrNil(result.ExpiresAt),
		AccessClaims: accessclaims.FromJWT(result.Claims),
	})
	return resp, nil
}

// ============ 错误辅助 ============

// internalErr 把内部错误转成 Connect 错误并记到当前 span
// (请求取消 → canceled、超时 → deadline_exceeded、其余 → internal; 见 pkg/rpcerror)。
func internalErr(ctx context.Context, err error) error {
	rpcerror.Helper() // 调用栈从调用 internalErr 的处理函数开始
	return rpcerror.Internal(ctx, err)
}

func invalidArg(err error) error {
	return connect.NewError(connect.CodeInvalidArgument, err)
}

func timestampOrNil(t time.Time) *timestamppb.Timestamp {
	if t.IsZero() {
		return nil
	}
	return timestamppb.New(t)
}

// verifyFailure 构造 unauthenticated 错误并附上结构化原因, 调用方据 detail 判断, 不读文案。
func verifyFailure(err error, reason authv1.VerifyFailure_Reason) error {
	cerr := connect.NewError(connect.CodeUnauthenticated, err)
	if detail, derr := connect.NewErrorDetail(&authv1.VerifyFailure{Reason: reason}); derr == nil {
		cerr.AddDetail(detail)
	}
	return cerr
}
