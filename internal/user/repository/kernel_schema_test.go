package repository

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/bukahou/akasha/pkg/idp/localaccount/sqlstore"
)

// kernelSchemaFile 身份内核自带的表, 仓里的抄本: 建测试库与给生产写建表步骤用的都是它。
const kernelSchemaFile = "../identity_kernel_schema.sql"

// kernelSchema 照内核给的步骤拼出抄本该有的样子。
func kernelSchema() string {
	var b strings.Builder
	b.WriteString("-- 身份内核 (akasha pkg/idp 的 localaccount/sqlstore) 自带的表: 登录失败与发码的计数、验证码与设定码、流程状态。\n")
	b.WriteString("-- 语句由内核给, 这里是逐字的抄本 (有测试比对), ⛔ 不手改; 内核加新的一步时, 在末尾接着抄。\n")
	b.WriteString("-- 口令、会话、吊销纪元三张用不到 (口令在 users, 会话在 user_sessions, 纪元在 Redis), 随同一步建出来, 空着。\n")
	for _, step := range sqlstore.MySQL.Migrations() {
		for _, statement := range step.Statements {
			b.WriteString("\n" + strings.TrimSpace(statement) + ";\n")
		}
	}
	return b.String()
}

// 抄本与内核给的逐字一致。升级内核后变红 = 它加了新的一步: 先按新的一步改生产库, 再更新抄本。
func TestKernelSchema_抄本与内核一致(t *testing.T) {
	if os.Getenv("GEASS_UPDATE_KERNEL_SCHEMA") == "1" {
		if err := os.WriteFile(kernelSchemaFile, []byte(kernelSchema()), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got, err := os.ReadFile(kernelSchemaFile)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != kernelSchema() {
		t.Error("identity_kernel_schema.sql 与内核给的不一致 (GEASS_UPDATE_KERNEL_SCHEMA=1 重写一份)")
	}
}

// 照抄本建出来的库, 内核认得版本。
func TestKernelSchema_建出来的库过得了版本核对(t *testing.T) {
	db, err := openTestDB(t).DB()
	if err != nil {
		t.Fatal(err)
	}
	if err := sqlstore.CheckSchema(context.Background(), db, sqlstore.MySQL); err != nil {
		t.Errorf("启动时会被拒绝: %v", err)
	}
}
