package browse

import (
	"context"
	"testing"

	"connectrpc.com/connect"

	moviev1 "github.com/bukahou/geass/gen/media/movie/v1"
	"github.com/bukahou/geass/gen/media/movie/v1/moviev1connect"
	tagv1 "github.com/bukahou/geass/gen/media/tag/v1"
	"github.com/bukahou/geass/gen/media/tag/v1/tagv1connect"
	api "github.com/bukahou/geass/gen/openapi/v2"
	"github.com/bukahou/geass/internal/gateway/client"
)

// fakeMovieRelated: 自身 id=1, 主演串含三个人; 每个维度都返回另一部 (id=2), 让每组都有内容。
type fakeMovieRelated struct {
	moviev1connect.MovieServiceClient
	actorAsked string
}

func otherMovie() *moviev1.Page {
	return &moviev1.Page{Items: []*moviev1.Movie{{Id: 2, TitleCn: "另一部"}}, Total: 1}
}
func (f *fakeMovieRelated) GetByID(context.Context, *connect.Request[moviev1.GetByIDRequest]) (*connect.Response[moviev1.GetByIDResponse], error) {
	return connect.NewResponse(&moviev1.GetByIDResponse{Detail: &moviev1.MovieDetail{
		Movie:  &moviev1.Movie{Id: 1, Actors: "马龙·白兰度, 阿尔·帕西诺,詹姆斯·肯恩", Director: "科波拉", Country: "美国"},
		TagIds: []int64{5, 14},
	}}), nil
}
func (f *fakeMovieRelated) ListByActor(_ context.Context, r *connect.Request[moviev1.ListByActorRequest]) (*connect.Response[moviev1.ListByActorResponse], error) {
	f.actorAsked = r.Msg.GetActor()
	return connect.NewResponse(&moviev1.ListByActorResponse{Page: otherMovie()}), nil
}
func (f *fakeMovieRelated) ListByDirector(context.Context, *connect.Request[moviev1.ListByDirectorRequest]) (*connect.Response[moviev1.ListByDirectorResponse], error) {
	return connect.NewResponse(&moviev1.ListByDirectorResponse{Page: otherMovie()}), nil
}
func (f *fakeMovieRelated) ListByTags(context.Context, *connect.Request[moviev1.ListByTagsRequest]) (*connect.Response[moviev1.ListByTagsResponse], error) {
	return connect.NewResponse(&moviev1.ListByTagsResponse{Page: otherMovie()}), nil
}
func (f *fakeMovieRelated) ListByCountry(context.Context, *connect.Request[moviev1.ListByCountryRequest]) (*connect.Response[moviev1.ListByCountryResponse], error) {
	return connect.NewResponse(&moviev1.ListByCountryResponse{Page: otherMovie()}), nil
}

type fakeTagNames struct{ tagv1connect.TagServiceClient }

func (fakeTagNames) ListByIDs(context.Context, *connect.Request[tagv1.ListByIDsRequest]) (*connect.Response[tagv1.ListByIDsResponse], error) {
	return connect.NewResponse(&tagv1.ListByIDsResponse{Items: []*tagv1.Tag{{Id: 5, Name: "犯罪"}, {Id: 14, Name: "剧情"}}}), nil
}

// 「同一主演」的 facet 是「查看更多」原样交给 by-facet 的值: 必须是这一组实际查的那一个人,
// ⛔ 不能是逗号拼起来的全部演员 (by-facet 按单个演员查, 拼起来的串永远查不到)。
// 阳性对照: 标签组仍是逗号拼的 id 串, values 与 value 一致。
func Test相关_同一主演的facet是单个人(t *testing.T) {
	f := &fakeMovieRelated{}
	h := &Handler{media: &client.MediaClients{Movie: f, Tag: fakeTagNames{}}}
	out, err := h.GetMovieRelated(context.Background(), api.GetMovieRelatedRequestObject{Id: 1})
	if err != nil {
		t.Fatal(err)
	}
	groups := map[string]api.RelatedGroup{}
	for _, g := range out.(api.GetMovieRelated200JSONResponse).Groups {
		groups[g.Key] = g
	}
	actor, ok := groups["sameActor"]
	if !ok {
		t.Fatalf("应有同一主演组, 实际 %v", groups)
	}
	if actor.Facet.Value != f.actorAsked || actor.Facet.Value != "马龙·白兰度" {
		t.Errorf("facet.value 应是这一组查的那个人 %q, 实际 %q", f.actorAsked, actor.Facet.Value)
	}
	if actor.Facet.Values != nil {
		t.Errorf("演员维度不该带 values (契约里 values 只给标签 id), 实际 %v", *actor.Facet.Values)
	}
	tag, ok := groups["sameTags"]
	if !ok {
		t.Fatalf("应有同题材组, 实际 %v", groups)
	}
	if tag.Facet.Value != "5,14" || tag.Facet.Values == nil || len(*tag.Facet.Values) != 2 {
		t.Errorf("对照: 标签组应是 id 串 5,14 且 values 两项, 实际 %q %v", tag.Facet.Value, tag.Facet.Values)
	}
}
