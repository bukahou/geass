package library

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"connectrpc.com/connect"

	libraryv1 "github.com/bukahou/geass/gen/library/v1"
	"github.com/bukahou/geass/gen/library/v1/libraryv1connect"
	"github.com/bukahou/geass/internal/testdb"
	"github.com/bukahou/geass/pkg/binuuid"
)

// libraryClient 走生产同一个 handler 的客户端, 看到的是对外的错误码 (service 到 api 的翻译都在内)。
func libraryClient(t *testing.T, repo Repository) libraryv1connect.LibraryServiceClient {
	t.Helper()
	mux := http.NewServeMux()
	mux.Handle(NewLibraryHandler(NewLibraryAPI(NewLibraryService(repo, nil, nil, nil), nil)))
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return libraryv1connect.NewLibraryServiceClient(srv.Client(), srv.URL)
}

func as[T any](user binuuid.ID, msg *T) *connect.Request[T] {
	req := connect.NewRequest(msg)
	req.Header().Set(MetadataKeyUserID, user.String())
	return req
}

// collectionOps 按编号操作一个片单的全部 RPC (顺序固定: 删除放最后)。
var collectionOps = []struct {
	name string
	call func(ctx context.Context, c libraryv1connect.LibraryServiceClient, user binuuid.ID, id int64) error
}{
	{"打开", func(ctx context.Context, c libraryv1connect.LibraryServiceClient, u binuuid.ID, id int64) error {
		_, err := c.GetCollection(ctx, as(u, &libraryv1.GetCollectionRequest{Id: id, Page: 1, PageSize: 10}))
		return err
	}},
	{"改名", func(ctx context.Context, c libraryv1connect.LibraryServiceClient, u binuuid.ID, id int64) error {
		_, err := c.UpdateCollection(ctx, as(u, &libraryv1.UpdateCollectionRequest{Id: id, Name: "新名字"}))
		return err
	}},
	{"加一部", func(ctx context.Context, c libraryv1connect.LibraryServiceClient, u binuuid.ID, id int64) error {
		_, err := c.AddItem(ctx, as(u, &libraryv1.AddItemRequest{CollectionId: id, Media: &libraryv1.MediaRef{MediaType: "anime", MediaId: 1}}))
		return err
	}},
	{"移出一部", func(ctx context.Context, c libraryv1connect.LibraryServiceClient, u binuuid.ID, id int64) error {
		_, err := c.RemoveItem(ctx, as(u, &libraryv1.RemoveItemRequest{CollectionId: id, Media: &libraryv1.MediaRef{MediaType: "anime", MediaId: 1}}))
		return err
	}},
	{"删除", func(ctx context.Context, c libraryv1connect.LibraryServiceClient, u binuuid.ID, id int64) error {
		_, err := c.DeleteCollection(ctx, as(u, &libraryv1.DeleteCollectionRequest{Id: id}))
		return err
	}},
}

// ⭐ 每条按编号操作片单的路: 没有这个片单 / 是别人的 → not_found; 没查成 → internal, ⛔ 不互相顶替。
func Test片单按编号操作_没有与没查成对外分得开(t *testing.T) {
	ctx, me, other := context.Background(), binuuid.MustNew(), binuuid.MustNew()
	const mine, others = 5, 6
	newCollections := func() *fakeRepo {
		r := newRepo()
		r.colls[mine] = &Collection{ID: mine, UserID: me, Kind: KindManual}
		r.colls[others] = &Collection{ID: others, UserID: other, Kind: KindManual}
		return r
	}
	for _, op := range collectionOps {
		t.Run(op.name, func(t *testing.T) {
			for name, id := range map[string]int64{"不存在": 404, "别人的": others, "0": 0, "负数": -9} {
				if err := op.call(ctx, libraryClient(t, newCollections()), me, id); connect.CodeOf(err) != connect.CodeNotFound {
					t.Errorf("%s: 应为 not_found, 实际 %v", name, err)
				}
			}
			down := newCollections()
			down.getErr = errors.New("假故障")
			if err := op.call(ctx, libraryClient(t, down), me, mine); connect.CodeOf(err) != connect.CodeInternal {
				t.Errorf("没查成: 应为 internal, 实际 %v", err)
			}
			if err := op.call(ctx, libraryClient(t, newCollections()), me, mine); err != nil {
				t.Errorf("对照: 自己的片单应成功, 实际 %v", err)
			}
		})
	}
}

// ⭐ 改名写完、重读之前片单被另一个请求删掉: 是「没有了」, 不是内部错误。
func Test片单改名_途中被删对外是没有(t *testing.T) {
	r, me := newRepo(), binuuid.MustNew()
	r.colls[5] = &Collection{ID: 5, UserID: me, Kind: KindManual}
	r.goneAfterUpdate = true
	_, err := libraryClient(t, r).UpdateCollection(context.Background(), as(me, &libraryv1.UpdateCollectionRequest{Id: 5, Name: "新名字"}))
	if connect.CodeOf(err) != connect.CodeNotFound {
		t.Fatalf("应为 not_found, 实际 %v", err)
	}
}

// ⭐ 部数取不到时改名整个不做: ⛔ 不改完再答「0 部」。
func Test片单改名_部数取不到时不改名也不答0部(t *testing.T) {
	r, me := newRepo(), binuuid.MustNew()
	r.colls[5] = &Collection{ID: 5, UserID: me, Kind: KindManual}
	r.countErr = errors.New("假故障")
	got, err := libraryClient(t, r).UpdateCollection(context.Background(), as(me, &libraryv1.UpdateCollectionRequest{Id: 5, Name: "新名字"}))
	if connect.CodeOf(err) != connect.CodeInternal || r.updated != nil {
		t.Fatalf("应为 internal 且没有改名, 实际 %+v err=%v 改了 %v", got, err, r.updated)
	}
}

// 同一组操作经真的仓储: 假仓储说「没有」的方式必须与它一致。
func Test片单按编号操作_真的仓储_没有时对外是没有(t *testing.T) {
	db := testdb.Open(t)
	ctx, me, other := context.Background(), binuuid.MustNew(), binuuid.MustNew()
	others := &Collection{UserID: other, Name: "别人的", Kind: KindManual}
	if err := db.Create(others).Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Delete(&Collection{}, "user_id = ?", other) })

	c := libraryClient(t, NewLibraryRepository(db))
	for _, op := range collectionOps {
		for name, id := range map[string]int64{"不存在": 1 << 60, "别人的": others.ID, "0": 0, "负数": -9} {
			if err := op.call(ctx, c, me, id); connect.CodeOf(err) != connect.CodeNotFound {
				t.Errorf("%s · %s: 应为 not_found, 实际 %v", op.name, name, err)
			}
		}
	}
}
