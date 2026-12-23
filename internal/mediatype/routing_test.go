package mediatype_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/bukahou/geass/internal/favorite"
	"github.com/bukahou/geass/internal/history"
	"github.com/bukahou/geass/internal/library"
	libraryclient "github.com/bukahou/geass/internal/library/client"
	"github.com/bukahou/geass/internal/mediaclient"
	"github.com/bukahou/geass/internal/mediatype"
)

// mediaRecorder 假的 media 服务: 什么都不回, 只记被调到的路径 (/media.<资源>.v1.XxxService/方法)。
type mediaRecorder struct {
	mu    sync.Mutex
	paths []string
}

func (r *mediaRecorder) start(t *testing.T) string {
	t.Helper()
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		r.mu.Lock()
		r.paths = append(r.paths, req.URL.Path)
		r.mu.Unlock()
		w.WriteHeader(http.StatusNotImplemented)
	}))
	srv.Config.Protocols = new(http.Protocols)
	srv.Config.Protocols.SetHTTP1(true)
	srv.Config.Protocols.SetUnencryptedHTTP2(true)
	srv.Start()
	t.Cleanup(srv.Close)
	return srv.URL
}

func (r *mediaRecorder) take() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	taken := r.paths
	r.paths = nil
	return taken
}

// 收藏与历史收下的每一类, 补卡片时都要问到它自己的那个 media 服务; 能追的每一类都问得到最新集数。
// usage_test 只看 case 写没写, 这里看它转到了哪里 (复制一段忘了改服务名, 症状是标题张冠李戴)。
func TestSupportedTypesReachTheirService(t *testing.T) {
	media := &mediaRecorder{}
	url := media.start(t)
	cards := mediaclient.NewMediaClient(url)
	episodes := libraryclient.NewEpisodeClient(url)
	for _, k := range mediatype.All() {
		own := "/media." + k.PublicName + ".v1."
		reached := func() bool {
			paths := media.take()
			return len(paths) == 1 && strings.HasPrefix(paths[0], own)
		}
		_, _ = cards.BatchGetByType(context.Background(), k.Name, []int64{1})
		if supported := favorite.IsValidMediaType(k.Name) || history.IsValidMediaType(k.Name); reached() != supported {
			t.Errorf("%s: 收藏 / 历史收不收 = %v, 而补卡片问不问得到它的服务正好相反", k.Name, supported)
		}
		_, _ = episodes.LatestEpisodes(context.Background(), k.Name, []int64{1})
		if !reached() && library.IsFollowable(k.Name) {
			t.Errorf("%s 能追, 却问不到它的最新集数", k.Name)
		}
	}
}

// 收下的类型库里要存得下: media_type 是枚举列, 少一个值就是写入时报错。
func TestSupportedTypesFitTheColumn(t *testing.T) {
	for schema, accepts := range map[string]func(string) bool{
		"../favorite/schema.sql": favorite.IsValidMediaType,
		"../history/schema.sql":  history.IsValidMediaType,
	} {
		text, err := os.ReadFile(schema)
		if err != nil {
			t.Fatal(err)
		}
		columns := regexp.MustCompile("`media_type` enum\\(([^)]*)\\)").FindAllStringSubmatch(string(text), -1)
		if len(columns) == 0 {
			t.Fatalf("%s 里没有找到 media_type 枚举列", schema)
		}
		for _, column := range columns {
			for _, k := range mediatype.All() {
				if accepts(k.Name) && !strings.Contains(column[1], "'"+k.Name+"'") {
					t.Errorf("%s: 收 %s, 而枚举列 (%s) 里没有它", schema, k.Name, column[1])
				}
			}
		}
	}
}
