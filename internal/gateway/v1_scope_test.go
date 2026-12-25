package gateway_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"

	authv1 "github.com/bukahou/geass/gen/auth/v1"
	"github.com/bukahou/geass/internal/gateway/client"
	"github.com/bukahou/geass/internal/gateway/config"
	"github.com/bukahou/geass/internal/gateway/keywordguard"
	"github.com/bukahou/geass/internal/gateway/middleware"
)

// gateway.yaml 只有登录这一组接口; 新接口写进 gateway-v2.yaml。
func TestV1契约_只有登录(t *testing.T) {
	byGroup := map[string]int{}
	for _, op := range readOperations(t, "../../api/openapi/gateway.yaml") {
		group := strings.Join(strings.SplitN(op.name, "/", 4)[:3], "/") // "post /api/auth/login" → "post /api/auth"
		byGroup[strings.Fields(group)[1]]++
		if op.takesKeyword {
			t.Errorf("%s 能带关键词, 而 v1 没有接 keywordguard", op.name)
		}
	}
	if len(byGroup) != 1 || byGroup["/api/auth"] != 11 {
		t.Errorf("应只有登录 11 个, 实际 %v", byGroup)
	}
}

// 两份契约里定义的组件都有人引用, 引用的都有定义。
func Test契约_没有悬空的组件(t *testing.T) {
	kindStart := regexp.MustCompile(`^  (\w+):$`)
	nameStart := regexp.MustCompile(`^    (\w+):$`)
	reference := regexp.MustCompile(`#/components/(\w+/\w+)`)
	for _, file := range []string{"../../api/openapi/gateway.yaml", "../../api/openapi/gateway-v2.yaml"} {
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		defined, referenced := map[string]bool{}, map[string]bool{}
		inComponents, kind := false, ""
		for line := range strings.Lines(string(raw)) {
			line = strings.TrimRight(line, "\n")
			if strings.HasPrefix(strings.TrimSpace(line), "#") {
				continue
			}
			for _, m := range reference.FindAllStringSubmatch(line, -1) {
				referenced[m[1]] = true
			}
			if len(line) > 0 && line[0] != ' ' {
				inComponents = line == "components:"
			}
			if !inComponents {
				continue
			}
			if m := kindStart.FindStringSubmatch(line); m != nil {
				kind = m[1]
			} else if m := nameStart.FindStringSubmatch(line); m != nil && kind != "securitySchemes" {
				defined[kind+"/"+m[1]] = true
			}
		}
		if len(defined) < 10 {
			t.Fatalf("%s 只扫到 %d 个组件, 读契约的方式可能失灵了", file, len(defined))
		}
		for name := range defined {
			if !referenced[name] {
				t.Errorf("%s: 没有人引用 %s", file, name)
			}
		}
		for name := range referenced {
			if !defined[name] {
				t.Errorf("%s: 引用了没有定义的 %s", file, name)
			}
		}
	}
}

// retiredV1 已下线的 v1 接口 (POST 之外的写明方法)。
var retiredV1 = map[string]string{
	"anime":    "used-tags query used-years detail view",
	"drama":    "used-tags used-countries query used-years detail view",
	"av":       "used-tags actresses query detail view",
	"uraanime": "used-tags query used-years detail view",
	"threed":   "ranking by-tags search used-tags detail view",
	"clip":     "ranking by-tags by-actor search used-tags used-actors detail view",
	"movie":    "ranking by-tags by-director by-actor by-country by-year search used-tags used-directors used-actors used-countries used-years detail view",
	"favorite": "list toggle add remove GET:check check batch-check",
	"history":  "list play get-progress progress anime-progress",
	"user":     "info PUT: email/request email/confirm password",
	"admin": "users users/01a0ffff-0000-7000-8000-00000000f001/permissions DELETE:users/01a0ffff-0000-7000-8000-00000000f001/permissions " +
		"PUT:users/01a0ffff-0000-7000-8000-00000000f001/status " +
		"dashboard watch-trend content/ranking content/tag-heat content/watch-depth user-activity cache/status cache/purge",
}

// 已下线的地址与任何不存在的地址一样: 没登录 401, 登录后 404 (有没有权限都一样); 不会落到别的处理程序, 也不调下游。
// 配置里还留着旧前缀时 (公开的 / 要权限的 / 管理的) 也不会回出内容。
func Test已下线的v1地址(t *testing.T) {
	gw := newGatewayUnderTest(t, keywordguard.NewGuard(1000, 1000))
	t.Setenv("GEASS_AKASHA_COOKIE_SECURE", "true")
	t.Setenv("GEASS_GATEWAY_REVOCATION_STORE", "none")
	t.Setenv("GEASS_GATEWAY_CORS_ORIGINS", allowedOrigin)
	cfg, err := config.LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	withAuth := func(public, role, admin []string) http.Handler {
		return middleware.NewRESTAuth(tokenIsUserID{}, permissionsOf{"adult": "content:adult", "admin": "*"},
			cfg.RESTPublicPathList(), public, role, admin, nil,
			middleware.WithOptionalAuthPrefixes(cfg.RESTOptionalAuthPrefixList())).Handler(gw)
	}
	current := withAuth(cfg.RESTPublicPrefixList(), cfg.RESTRolePrefixList(), cfg.RESTAdminPrefixList())
	oldPrefixes := withAuth(append([]string{"/api/anime", "/api/drama", "/api/movie"}, cfg.RESTPublicPrefixList()...),
		append([]string{"/api/av", "/api/uraanime", "/api/threed", "/api/clip"}, cfg.RESTRolePrefixList()...),
		append([]string{"/api/admin"}, cfg.RESTAdminPrefixList()...))

	checked := 0
	for group, operations := range retiredV1 {
		for operation := range strings.FieldsSeq(operations) {
			method, name := http.MethodPost, operation
			if m, rest, found := strings.Cut(operation, ":"); found {
				method, name = m, rest
			}
			path := strings.TrimSuffix("/api/"+group+"/"+name, "/")
			checked++
			for who, want := range map[string]int{"": http.StatusUnauthorized, "plain": http.StatusNotFound, "adult": http.StatusNotFound, "admin": http.StatusNotFound} {
				if rec := request(current, method, path, who); rec.Code != want {
					t.Errorf("%s %s (%q) 应为 %d, 实际 %d %s", method, path, who, want, rec.Code, rec.Body)
				}
				if rec := request(oldPrefixes, method, path, who); rec.Code != http.StatusNotFound && rec.Code != http.StatusUnauthorized && rec.Code != http.StatusForbidden {
					t.Errorf("旧前缀还在时 %s %s (%q) 应为 401 / 403 / 404, 实际 %d %s", method, path, who, rec.Code, rec.Body)
				}
			}
		}
	}
	if checked != 78 {
		t.Fatalf("应核对 78 个, 实际 %d 个", checked)
	}
	if n := gw.downstreamCalls.Load(); n != 0 {
		t.Errorf("一次下游都不该调, 实际 %d 次", n)
	}
	// 对照: 同一套装配下, 还在的接口走得到下游
	if request(current, http.MethodPost, "/api/auth/login", ""); gw.downstreamCalls.Load() == 0 {
		t.Error("对照: 登录接口应走到下游")
	}
}

func request(h http.Handler, method, path, token string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(`{"id":1}`))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set(middleware.AuthHeaderName, middleware.BearerPrefix+token)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// tokenIsUserID 把 token 原样当成用户编号, 不触网。
type tokenIsUserID struct{}

func (tokenIsUserID) Verify(_ context.Context, token string) (*client.VerifyResult, error) {
	return &client.VerifyResult{Claims: &authv1.AccessClaims{UserId: token, Username: token}}, nil
}

// permissionsOf 用户编号 → 权限, 没列的没有权限。
type permissionsOf map[string]string

func (p permissionsOf) GetPermissions(_ context.Context, userID string) ([]string, bool, error) {
	if permission := p[userID]; permission != "" {
		return []string{permission}, true, nil
	}
	return []string{}, true, nil
}
