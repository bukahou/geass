package v2

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"connectrpc.com/connect"
	"github.com/caarlos0/env/v11"

	authv1 "github.com/bukahou/geass/gen/auth/v1"
	"github.com/bukahou/geass/gen/favorite/v1/favoritev1connect"
	"github.com/bukahou/geass/gen/history/v1/historyv1connect"
	"github.com/bukahou/geass/gen/library/v1/libraryv1connect"
	"github.com/bukahou/geass/gen/user/v1/userv1connect"
	"github.com/bukahou/geass/internal/gateway/client"
	"github.com/bukahou/geass/internal/gateway/config"
	"github.com/bukahou/geass/internal/gateway/middleware"
	"github.com/bukahou/geass/internal/mediatype"
	"github.com/bukahou/geass/pkg/permission"
)

// 不问私密权限的接口与原因; 名单里的接口真的没有拦才算数 (拦了就从名单里删掉)。
var notGated = map[string]string{
	"RemoveFavorite":       "只删自己的记录, 权限被收回的人也要能删",
	"UnfollowMedia":        "同上",
	"ClearRating":          "同上",
	"RemoveCollectionItem": "同上",
	"CheckFavorites":       "只答自己收藏过哪几个编号, 不给作品的资料",
	"CheckFollows":         "只答自己追没追, 不给作品的资料",
	"ListCollections":      "只答自己的哪些片单收了它, 不给作品的资料",
}

// typedRoute 一条能指名要私密内容的接口。
type typedRoute struct{ method, path, operation, target, body string }

// 契约里每一条能指名私密类型的接口 (类型写在路径里、查询参数里、请求体里, 或 domain=private),
// 对每个私密类型都走一遍完整的一层: 没登录 401, 登录了没有权限 403, 而且都在取数之前。
//
// 接口清单与类型清单都不是手写的: 新接口忘了门禁、新类型漏了一处, 都在这里失败。
func TestPrivateContentNeedsPermission(t *testing.T) {
	routes := typedRoutes(t)
	if len(routes) < 30 {
		t.Fatalf("只找到 %d 条能指名类型的接口, 读契约的方式可能失灵了", len(routes))
	}
	stack := gatewayStack(t)
	seen := map[string]bool{}
	for _, route := range routes {
		for _, kind := range mediatype.Private() {
			target := strings.ReplaceAll(route.target, "TYPE", kind.PublicName)
			body := strings.ReplaceAll(route.body, "TYPE", kind.PublicName)
			guest, plain := request(stack, route.method, target, body, ""), request(stack, route.method, target, body, "plain")
			if notGated[route.operation] != "" {
				seen[route.operation] = true
				if plain == http.StatusForbidden {
					t.Errorf("%s %s 拦住了没有权限的人, 从 notGated 里删掉", route.method, target)
				}
				continue
			}
			if guest != http.StatusUnauthorized || plain != http.StatusForbidden {
				t.Errorf("%s %s (%s): 没登录应 401 实际 %d, 没有权限应 403 实际 %d", route.method, target, route.operation, guest, plain)
			}
		}
	}
	for operation := range notGated {
		if !seen[operation] {
			t.Errorf("notGated 里的 %s 已经没有对应的接口", operation)
		}
	}
	// 对照: 有权限的人过得了同一层, 接着去取数才失败
	if got := request(stack, http.MethodGet, "/api/v2/detail/av/1", "", "adult"); got < http.StatusInternalServerError {
		t.Errorf("有权限的人应走到取数, 实际 %d", got)
	}
}

func request(stack http.Handler, method, target, body, token string) int {
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	stack.ServeHTTP(rec, req)
	return rec.Code
}

// gatewayStack 默认配置的验签 + 权限中间件, 后面是完整的 v2 处理函数。下游全部连不上: 过了门禁的请求得到 5xx。
func gatewayStack(t *testing.T) http.Handler {
	t.Helper()
	// 只取代码里的默认值: 必填项给占位, 不读运行测试的机器上设了什么
	var c config.Config
	required := map[string]string{
		"GEASS_GATEWAY_REVOCATION_STORE": "none", "GEASS_AKASHA_COOKIE_SECURE": "true", "GEASS_GATEWAY_CORS_ORIGINS": "https://example.com",
	}
	if err := env.ParseWithOptions(&c, env.Options{Environment: required}); err != nil {
		t.Fatal(err)
	}
	const nowhere = "http://127.0.0.1:1"
	dependencies := []any{
		statusWriter{}, tokenPermissions{}, client.NewMediaClients(nowhere),
		historyv1connect.NewHistoryServiceClient(http.DefaultClient, nowhere),
		favoritev1connect.NewFavoriteServiceClient(http.DefaultClient, nowhere),
		libraryv1connect.NewLibraryServiceClient(http.DefaultClient, nowhere),
		userv1connect.NewUserServiceClient(http.DefaultClient, nowhere),
	}
	// 按类型填参数, 与门禁无关的留空
	construct := reflect.ValueOf(NewHandler)
	args := make([]reflect.Value, construct.Type().NumIn())
	for i := range args {
		want := construct.Type().In(i)
		args[i] = reflect.Zero(want)
		for _, dependency := range dependencies {
			if reflect.TypeOf(dependency).AssignableTo(want) {
				args[i] = reflect.ValueOf(dependency)
				break
			}
		}
	}
	handler := construct.Call(args)[0].Interface().(http.Handler)
	return middleware.NewRESTAuth(tokenAuth{}, tokenPermissions{}, c.RESTPublicPathList(), c.RESTPublicPrefixList(),
		c.RESTRolePrefixList(), c.RESTAdminPrefixList(), nil,
		middleware.WithOptionalAuthPrefixes(c.RESTOptionalAuthPrefixList())).Handler(handler)
}

type statusWriter struct{}

func (statusWriter) WriteError(w http.ResponseWriter, _ *http.Request, err error) {
	switch connect.CodeOf(err) {
	case connect.CodeUnauthenticated:
		w.WriteHeader(http.StatusUnauthorized)
	case connect.CodePermissionDenied:
		w.WriteHeader(http.StatusForbidden)
	default:
		w.WriteHeader(http.StatusInternalServerError)
	}
}
func (statusWriter) WriteBindError(w http.ResponseWriter, _ *http.Request, _ error) {
	w.WriteHeader(http.StatusBadRequest)
}

// tokenAuth / tokenPermissions: 令牌就是用户名, 名叫 adult 的有私密权限。
type tokenAuth struct{}

func (tokenAuth) Verify(_ context.Context, token string) (*client.VerifyResult, error) {
	return &client.VerifyResult{Claims: &authv1.AccessClaims{UserId: token}}, nil
}

type tokenPermissions struct{}

func (tokenPermissions) GetPermissions(_ context.Context, userID string) ([]string, bool, error) {
	if userID == "adult" {
		return []string{permission.ContentAdult}, true, nil
	}
	return nil, true, nil
}

// typedRoutes 从生成的契约代码里取出能指名私密内容的接口 (后台除外: 它按管理员权限整棵拦)。
func typedRoutes(t *testing.T) []typedRoute {
	t.Helper()
	text, err := os.ReadFile("../../../gen/openapi/v2/gateway_v2.gen.go")
	if err != nil {
		t.Fatal(err)
	}
	source := string(text)
	structs := map[string]string{}
	for _, m := range regexp.MustCompile(`(?ms)^type (\w+) struct \{\n(.*?)^\}`).FindAllStringSubmatch(source, -1) {
		structs[m[1]] = m[2]
	}
	bodies := map[string]string{}
	for _, m := range regexp.MustCompile(`(?m)^type (\w+)JSONRequestBody = (\w+)$`).FindAllStringSubmatch(source, -1) {
		bodies[m[1]] = m[2]
	}
	parameter := func(fields, goType string) string {
		m := regexp.MustCompile(`\s\*?` + goType + ` +` + "`form:\"(\\w+)").FindStringSubmatch(fields)
		if m == nil {
			return ""
		}
		return m[1]
	}
	var out []typedRoute
	for _, m := range regexp.MustCompile(`HandleFunc\(http\.Method(\w+)\+" "\+options\.BaseURL\+"([^"]+)", wrapper\.(\w+)\)`).FindAllStringSubmatch(source, -1) {
		route := typedRoute{method: strings.ToUpper(m[1]), path: m[2], operation: m[3]}
		if strings.HasPrefix(route.path, "/api/v2/admin/") {
			continue
		}
		route.target = strings.ReplaceAll(route.path, "{mediaType}", "TYPE")
		route.target = regexp.MustCompile(`\{\w+\}`).ReplaceAllString(route.target, "1")
		params := structs[route.operation+"Params"]
		var query []string
		if name := parameter(params, "MediaType"); name != "" {
			query = append(query, name+"=TYPE")
		}
		if name := parameter(params, "ContentDomain"); name != "" {
			query = append(query, name+"=private")
		}
		if strings.Contains(structs[bodies[route.operation]], "`json:\"mediaType\"`") {
			route.body = `{"mediaType":"TYPE","mediaId":1,"watchedSeconds":1,"totalSeconds":2}`
		} else if bodies[route.operation] != "" {
			route.body = `{}`
		}
		ownPath := false
		for _, k := range mediatype.Private() {
			ownPath = ownPath || strings.HasPrefix(route.path+"/", "/api/v2/browse/"+k.PublicName+"/")
		}
		if !ownPath && len(query) == 0 && !strings.Contains(route.target+route.body, "TYPE") {
			continue
		}
		// 其余必填的查询参数给一个占位值, 免得在到门禁之前就因为缺参数被拒
		for _, required := range regexp.MustCompile("(?m)^\\s+\\w+ +[^*\\s]\\S* +`form:\"(\\w+)").FindAllStringSubmatch(params, -1) {
			if !strings.Contains(strings.Join(query, "&"), required[1]+"=") {
				query = append(query, required[1]+"=1")
			}
		}
		if len(query) > 0 {
			route.target += "?" + strings.Join(query, "&")
		}
		out = append(out, route)
	}
	return out
}
