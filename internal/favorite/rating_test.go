package favorite

import (
	"context"
	"testing"

	"connectrpc.com/connect"

	favoritev1 "github.com/bukahou/geass/gen/favorite/v1"
	"github.com/bukahou/geass/pkg/binuuid"
)

// memRatingRepo 内存版 ratings 表, 语义照真实表: 主键 (user, type, id); 同一分数重复写 = 行没变 (changed=false)。
// 记下每个方法被调了几次 —— 参数错误与访客都不该碰库。
type memRatingRepo struct {
	rows  map[ratingKey]int32
	calls int
}

type ratingKey struct {
	user binuuid.ID
	mt   string
	id   int64
}

func newMemRatingRepo() *memRatingRepo { return &memRatingRepo{rows: map[ratingKey]int32{}} }

func (m *memRatingRepo) UpsertRating(_ context.Context, r *Rating) (bool, error) {
	m.calls++
	k := ratingKey{r.UserID, r.MediaType, r.MediaID}
	if old, ok := m.rows[k]; ok && old == r.Stars {
		return false, nil
	}
	m.rows[k] = r.Stars
	return true, nil
}

func (m *memRatingRepo) DeleteRating(_ context.Context, u binuuid.ID, mt string, id int64) (int64, error) {
	m.calls++
	k := ratingKey{u, mt, id}
	if _, ok := m.rows[k]; !ok {
		return 0, nil
	}
	delete(m.rows, k)
	return 1, nil
}

func (m *memRatingRepo) SelectRatings(_ context.Context, u binuuid.ID, mt string, ids []int64) ([]*Rating, error) {
	m.calls++
	var out []*Rating
	for _, id := range ids {
		if s, ok := m.rows[ratingKey{u, mt, id}]; ok {
			out = append(out, &Rating{UserID: u, MediaType: mt, MediaID: id, Stars: s})
		}
	}
	return out, nil
}

func (m *memRatingRepo) ListRatingsByType(_ context.Context, u binuuid.ID, mt string, limit int) ([]*Rating, error) {
	m.calls++
	var out []*Rating
	for k, s := range m.rows {
		if k.user == u && k.mt == mt && len(out) < limit {
			out = append(out, &Rating{UserID: u, MediaType: mt, MediaID: k.id, Stars: s})
		}
	}
	return out, nil
}

const testRatingUser = "00000000-0000-0000-0000-000000000001"

func withUser[T any](msg *T) *connect.Request[T] {
	r := connect.NewRequest(msg)
	r.Header().Set(MetadataKeyUserID, testRatingUser)
	return r
}

// ⭐ 能打分的类型只有 rateableTypes 一处: 目前只有 voice。
// 其余类型 (含白名单里的视频类型、本服务不存的 album / song、空串) 打分 / 清掉都 400, 且不碰库。
func Test评分_只有voice可打分_其余类型400且不碰库(t *testing.T) {
	repo := newMemRatingRepo()
	api := NewAPI(nil, NewRatingService(repo))
	ctx := context.Background()

	for _, mt := range []string{"anime", "av", "ura_anime", "drama", "movie", "threed", "clip", "album", "song", ""} {
		_, err := api.SetRating(ctx, withUser(&favoritev1.SetRatingRequest{MediaType: mt, MediaId: 7, Stars: 3}))
		if connect.CodeOf(err) != connect.CodeInvalidArgument {
			t.Errorf("给 %q 打分应 400, 实际 %v", mt, err)
		}
		_, err = api.ClearRating(ctx, withUser(&favoritev1.ClearRatingRequest{MediaType: mt, MediaId: 7}))
		if connect.CodeOf(err) != connect.CodeInvalidArgument {
			t.Errorf("清掉 %q 的评分应 400, 实际 %v", mt, err)
		}
	}
	if repo.calls != 0 {
		t.Fatalf("不可打分的类型不该碰库, 实际调了 %d 次", repo.calls)
	}
	// 阳性对照: voice 走到库
	if _, err := api.SetRating(ctx, withUser(&favoritev1.SetRatingRequest{MediaType: "voice", MediaId: 7, Stars: 3})); err != nil {
		t.Fatalf("voice 应能打分, 实际 %v", err)
	}
	if repo.calls != 1 {
		t.Fatalf("voice 打分应写库 1 次, 实际 %d", repo.calls)
	}
}

// 星数只收 1–5: 边界 1 与 5 成功, 0 / 6 / 负数 400 且不碰库; 缺 media_id (落成 0) 同样 400。
func Test评分_星数与作品id校验(t *testing.T) {
	repo := newMemRatingRepo()
	api := NewAPI(nil, NewRatingService(repo))
	ctx := context.Background()

	for _, stars := range []int32{0, 6, -1, 100} {
		_, err := api.SetRating(ctx, withUser(&favoritev1.SetRatingRequest{MediaType: "voice", MediaId: 7, Stars: stars}))
		if connect.CodeOf(err) != connect.CodeInvalidArgument {
			t.Errorf("%d 星应 400, 实际 %v", stars, err)
		}
	}
	for _, id := range []int64{0, -3} {
		if _, err := api.SetRating(ctx, withUser(&favoritev1.SetRatingRequest{MediaType: "voice", MediaId: id, Stars: 3})); connect.CodeOf(err) != connect.CodeInvalidArgument {
			t.Errorf("media_id=%d 打分应 400, 实际 %v", id, err)
		}
		if _, err := api.ClearRating(ctx, withUser(&favoritev1.ClearRatingRequest{MediaType: "voice", MediaId: id})); connect.CodeOf(err) != connect.CodeInvalidArgument {
			t.Errorf("media_id=%d 清掉应 400, 实际 %v", id, err)
		}
	}
	if repo.calls != 0 {
		t.Fatalf("参数错误不该碰库, 实际调了 %d 次", repo.calls)
	}
	for _, stars := range []int32{MinStars, MaxStars} {
		resp, err := api.SetRating(ctx, withUser(&favoritev1.SetRatingRequest{MediaType: "voice", MediaId: 7, Stars: stars}))
		if err != nil || resp.Msg.GetStars() != stars {
			t.Errorf("%d 星应成功并回显, 实际 %+v err=%v", stars, resp, err)
		}
	}
}

// 幂等: 重复设同一分数 / 清掉没打过的都回成功, 由 unchanged / not_rated 说明这次没有改动; 首次是对照。
func Test评分_幂等(t *testing.T) {
	api := NewAPI(nil, NewRatingService(newMemRatingRepo()))
	ctx := context.Background()
	set := func(stars int32) *favoritev1.SetRatingResponse {
		t.Helper()
		resp, err := api.SetRating(ctx, withUser(&favoritev1.SetRatingRequest{MediaType: "voice", MediaId: 7, Stars: stars}))
		if err != nil {
			t.Fatalf("打 %d 星失败: %v", stars, err)
		}
		return resp.Msg
	}
	clear := func() *favoritev1.ClearRatingResponse {
		t.Helper()
		resp, err := api.ClearRating(ctx, withUser(&favoritev1.ClearRatingRequest{MediaType: "voice", MediaId: 7}))
		if err != nil {
			t.Fatalf("清掉失败: %v", err)
		}
		return resp.Msg
	}

	if r := set(4); r.GetUnchanged() {
		t.Fatal("首次打分应是改动")
	}
	if r := set(4); !r.GetUnchanged() {
		t.Fatal("重复设同一分数应回 unchanged")
	}
	if r := set(2); r.GetUnchanged() || r.GetStars() != 2 {
		t.Fatalf("改分应是改动并回显新分数, 实际 %+v", r)
	}
	if r := clear(); r.GetNotRated() {
		t.Fatal("清掉已有评分应是改动")
	}
	if r := clear(); !r.GetNotRated() {
		t.Fatal("再清一次应回 not_rated")
	}
}

// 缺调用者 ⇒ 401 (三个 RPC 中写入口两条); CheckRatings 对访客只回答 rateable, 不碰库。
func Test评分_身份(t *testing.T) {
	repo := newMemRatingRepo()
	api := NewAPI(nil, NewRatingService(repo))
	ctx := context.Background()

	if _, err := api.SetRating(ctx, connect.NewRequest(&favoritev1.SetRatingRequest{MediaType: "voice", MediaId: 7, Stars: 3})); connect.CodeOf(err) != connect.CodeUnauthenticated {
		t.Errorf("无调用者打分应 401, 实际 %v", err)
	}
	if _, err := api.ClearRating(ctx, connect.NewRequest(&favoritev1.ClearRatingRequest{MediaType: "voice", MediaId: 7})); connect.CodeOf(err) != connect.CodeUnauthenticated {
		t.Errorf("无调用者清掉应 401, 实际 %v", err)
	}
	for mt, want := range map[string]bool{"voice": true, "anime": false, "album": false} {
		resp, err := api.CheckRatings(ctx, connect.NewRequest(&favoritev1.CheckRatingsRequest{MediaType: mt, MediaIds: []int64{7}}))
		if err != nil || resp.Msg.GetRateable() != want || len(resp.Msg.GetRatings()) != 0 {
			t.Errorf("访客查 %s: 应只回答 rateable=%v, 实际 %+v err=%v", mt, want, resp, err)
		}
	}
	if repo.calls != 0 {
		t.Fatalf("访客与参数错误不该碰库, 实际调了 %d 次", repo.calls)
	}
}

// CheckRatings: 只回打过分的那些; 不可打分的类型回 rateable=false 且不查库 (不报错); 超上限 400。
func Test评分_批量查(t *testing.T) {
	repo := newMemRatingRepo()
	api := NewAPI(nil, NewRatingService(repo))
	ctx := context.Background()
	for id, stars := range map[int64]int32{1: 5, 3: 2} {
		if _, err := api.SetRating(ctx, withUser(&favoritev1.SetRatingRequest{MediaType: "voice", MediaId: id, Stars: stars})); err != nil {
			t.Fatal(err)
		}
	}

	resp, err := api.CheckRatings(ctx, withUser(&favoritev1.CheckRatingsRequest{MediaType: "voice", MediaIds: []int64{1, 2, 3}}))
	if err != nil || !resp.Msg.GetRateable() {
		t.Fatalf("应可打分, 实际 %+v err=%v", resp, err)
	}
	got := map[int64]int32{}
	for _, r := range resp.Msg.GetRatings() {
		got[r.GetMediaId()] = r.GetStars()
	}
	if len(got) != 2 || got[1] != 5 || got[3] != 2 {
		t.Fatalf("应只回打过分的 1(5 星) 与 3(2 星), 实际 %v", got)
	}

	before := repo.calls
	resp, err = api.CheckRatings(ctx, withUser(&favoritev1.CheckRatingsRequest{MediaType: "anime", MediaIds: []int64{1}}))
	if err != nil || resp.Msg.GetRateable() || len(resp.Msg.GetRatings()) != 0 || repo.calls != before {
		t.Fatalf("不可打分的类型应回 rateable=false、空、不查库, 实际 %+v err=%v 查库 %d 次", resp, err, repo.calls-before)
	}

	tooMany := make([]int64, maxRatingCheckIDs+1)
	for i := range tooMany {
		tooMany[i] = int64(i + 1)
	}
	if _, err := api.CheckRatings(ctx, withUser(&favoritev1.CheckRatingsRequest{MediaType: "voice", MediaIds: tooMany})); connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("超过 %d 个应 400, 实际 %v", maxRatingCheckIDs, err)
	}
	// 对照: 恰好上限可以查
	if _, err := api.CheckRatings(ctx, withUser(&favoritev1.CheckRatingsRequest{MediaType: "voice", MediaIds: tooMany[:maxRatingCheckIDs]})); err != nil {
		t.Fatalf("恰好 %d 个应可查, 实际 %v", maxRatingCheckIDs, err)
	}
}
