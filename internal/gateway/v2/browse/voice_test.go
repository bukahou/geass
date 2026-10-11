package browse

import (
	"context"
	"testing"

	"connectrpc.com/connect"

	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/v2/shared"
)

// ⛔ 音声列表与相关推荐在取数之前必须过成人门禁。
// media 为 nil 时不 panic 本身就是"门禁在取数之前"的证据。
func Test音声_无权者被拒(t *testing.T) {
	h := &Handler{}
	ctx := shared.WithPermissionSet(context.Background()) // 登录但无 content:adult
	if _, err := h.ListVoice(ctx, api.ListVoiceRequestObject{}); code(t, err) != connect.CodePermissionDenied {
		t.Fatalf("ListVoice 期望 permission_denied, 实际 %v", err)
	}
	if _, err := h.GetVoiceRelated(ctx, api.GetVoiceRelatedRequestObject{Id: 1}); code(t, err) != connect.CodePermissionDenied {
		t.Fatalf("GetVoiceRelated 期望 permission_denied, 实际 %v", err)
	}
}

// voice 只支持 series / tag 两个维度; 作者等其它维度 400 (阳性对照: 有权限时不是被门禁拦下)。
func Test音声_不支持的维度报400(t *testing.T) {
	h := &Handler{}
	ctx := shared.WithPermissionSet(context.Background(), shared.PermContentAdult)
	_, err := h.BrowseByFacet(ctx, facetReq(api.MediaTypeVoice, api.FacetFieldActor))
	if got := code(t, err); got != connect.CodeInvalidArgument {
		t.Fatalf("voice + actor 期望 invalid_argument, 实际 %s", got)
	}
}
