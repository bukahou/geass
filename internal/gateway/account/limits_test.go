package account

import (
	"testing"

	"github.com/getkin/kin-openapi/openapi3"

	contract "github.com/bukahou/geass/api/openapi"
)

// 契约写的长度上限真的有人执行, 而且是同一个数。这一组不经过按契约校验的中间件, 漏写一处不会有别的地方拦。
func TestLimits_与契约相同(t *testing.T) {
	doc, err := openapi3.NewLoader().LoadFromData(contract.GatewayV2)
	if err != nil {
		t.Fatal(err)
	}
	enforced := map[string]map[string]int{
		"LoginInput":            {"username": maxLoginName, "password": maxPassword},
		"SendRegisterCodeInput": {"username": maxLoginName, "email": maxEmail},
		"RegisterInput":         {"username": maxLoginName, "password": maxPassword, "nickname": maxNickname, "email": maxEmail, "code": maxCode},
		"ForgotPasswordInput":   {"email": maxEmail},
		"ResetPasswordInput":    {"email": maxEmail, "code": maxCode, "link": maxLink, "newPassword": maxPassword},
		"SetupPasswordInput":    {"username": maxLoginName, "code": maxCode, "newPassword": maxPassword},
	}
	for name, limits := range enforced {
		schema := doc.Components.Schemas[name]
		if schema == nil {
			t.Fatalf("契约里没有 %s", name)
		}
		for field, ref := range schema.Value.Properties {
			if ref.Value.MaxLength == nil || int(*ref.Value.MaxLength) != limits[field] {
				t.Errorf("%s.%s: 契约写 %v, 执行的是 %d", name, field, ref.Value.MaxLength, limits[field])
			}
		}
		if len(schema.Value.Properties) != len(limits) {
			t.Errorf("%s: 契约有 %d 项, 这里核对 %d 项", name, len(schema.Value.Properties), len(limits))
		}
	}
}
