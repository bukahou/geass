package library

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/bukahou/geass/internal/gateway/client"
	"github.com/bukahou/geass/internal/mediatype"
)

// 片单里能放的每一类, 补卡片时都问到它自己的那个 media 服务 (专辑在 music 里)。
func TestFetchCardsReachesEachService(t *testing.T) {
	reached := make(chan string, 1)
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reached <- r.URL.Path
		w.WriteHeader(http.StatusNotImplemented)
	}))
	srv.Config.Protocols = new(http.Protocols)
	srv.Config.Protocols.SetHTTP1(true)
	srv.Config.Protocols.SetUnencryptedHTTP2(true)
	srv.Start()
	defer srv.Close()

	h := NewHandler(nil, client.NewMediaClients(srv.URL))
	for _, k := range mediatype.All() {
		want := "/media." + k.PublicName + ".v1."
		switch k.Name {
		case mediatype.Album:
			want = "/media.music.v1."
		case mediatype.Song: // 片单不收单曲
			want = ""
		}
		h.fetchCards(context.Background(), k.Name, []int64{1})
		got := ""
		select {
		case got = <-reached:
		default:
		}
		if want == "" && got != "" || !strings.HasPrefix(got, want) {
			t.Errorf("%s: 应问 %q, 实际 %q", k.Name, want, got)
		}
	}
}
