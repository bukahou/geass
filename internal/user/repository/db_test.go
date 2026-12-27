package repository

import (
	"testing"

	"gorm.io/gorm"

	"github.com/bukahou/geass/internal/testdb"
	"github.com/bukahou/geass/pkg/binuuid"
)

// openTestDB 连测试库; 没有 DSN 时跳过 (CI 里不许跳过, 见 internal/testdb)。
func openTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	return testdb.Open(t)
}

func mustParseID(t *testing.T, s string) binuuid.ID {
	t.Helper()
	id, err := binuuid.Parse(s)
	if err != nil {
		t.Fatal(err)
	}
	return id
}
