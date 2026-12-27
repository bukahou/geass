package auth

import (
	"context"
	"testing"
	"time"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/timestamppb"

	authv1 "github.com/bukahou/geass/gen/auth/v1"
)

func signAt(t *testing.T, issuedAt *timestamppb.Timestamp) (*authv1.SignResponse, *authv1.VerifyResponse, error) {
	t.Helper()
	api := newSignTestAPI(t)
	signed, err := api.Sign(context.Background(), connect.NewRequest(&authv1.SignRequest{
		TtlSeconds: 900, AccessClaims: &authv1.AccessClaims{UserId: signTestUser, SessionId: "42"}, IssuedAt: issuedAt,
	}))
	if err != nil {
		return nil, nil, err
	}
	verified, err := api.Verify(context.Background(), connect.NewRequest(&authv1.VerifyRequest{Token: signed.Msg.GetToken()}))
	if err != nil {
		t.Fatalf("刚签出的令牌验不过: %v", err)
	}
	return signed.Msg, verified.Msg, nil
}

// 给了签发时刻: 令牌里写的就是它, 早一点晚一点都行 (晚的那种是刚吊销过之后签的, 验签不能因此拒绝);
// 有效期仍从现在起算, 不因签发时刻提前而变短、推后而变长。
func TestSign_签发时刻由调用方给(t *testing.T) {
	for name, offset := range map[string]time.Duration{"早 5 秒": -5 * time.Second, "晚 2 秒": 2 * time.Second, "早 50 秒": -50 * time.Second} {
		before := time.Now()
		want := before.Add(offset)
		signed, verified, err := signAt(t, timestamppb.New(want))
		after := time.Now()
		if err != nil {
			t.Errorf("%s: 应签发成功: %v", name, err)
			continue
		}
		if got := verified.GetIssuedAt().GetSeconds(); got != want.Unix() || signed.GetIssuedAt().GetSeconds() != want.Unix() {
			t.Errorf("%s: 签发时刻应是 %d, 令牌里 %d、回答里 %d", name, want.Unix(), got, signed.GetIssuedAt().GetSeconds())
		}
		exp := verified.GetExpiresAt().GetSeconds()
		if exp < before.Add(900*time.Second).Unix() || exp > after.Add(900*time.Second).Unix() {
			t.Errorf("%s: 有效期应从现在起算 900 秒, 实际 %d (现在 %d)", name, exp, before.Unix())
		}
	}
}

// 不给就是现在 (旧版本的调用方不认识这个字段)。
func TestSign_不给签发时刻就是现在(t *testing.T) {
	before := time.Now().Unix()
	_, verified, err := signAt(t, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := verified.GetIssuedAt().GetSeconds(); got < before || got > time.Now().Unix() {
		t.Errorf("签发时刻应是现在 (%d), 实际 %d", before, got)
	}
}

// 离现在超过 1 分钟的不签: 早太多的一出来就可能已吊销, 晚太多的能躲过之后的吊销。
func TestSign_签发时刻离现在太远不签(t *testing.T) {
	for name, issuedAt := range map[string]*timestamppb.Timestamp{
		"早 2 分钟": timestamppb.New(time.Now().Add(-2 * time.Minute)),
		"晚 2 分钟": timestamppb.New(time.Now().Add(2 * time.Minute)),
		"1970 年": {},
		"不合法的值":  {Seconds: -1 << 62},
	} {
		if _, _, err := signAt(t, issuedAt); connect.CodeOf(err) != connect.CodeInvalidArgument {
			t.Errorf("%s: 应回 invalid_argument, 实际 %v", name, err)
		}
	}
}
