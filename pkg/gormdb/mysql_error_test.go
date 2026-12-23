package gormdb

import (
	"errors"
	"fmt"
	"testing"

	mysqldriver "github.com/go-sql-driver/mysql"
)

func Test按错误号认错误(t *testing.T) {
	wrapped := func(code uint16) error { return fmt.Errorf("外层: %w", &mysqldriver.MySQLError{Number: code}) }
	for _, tc := range []struct {
		err              error
		denied, conflict bool
	}{
		{wrapped(1142), true, false},
		{wrapped(1290), true, false},
		{wrapped(1213), false, true},
		{wrapped(9007), false, true},
		{wrapped(1062), false, false},
		{errors.New("command denied to user"), false, false}, // 只看错误号, 不看文字
		{nil, false, false},
	} {
		if IsWriteDenied(tc.err) != tc.denied || IsTransactionConflict(tc.err) != tc.conflict {
			t.Errorf("%v: 没权限 / 冲突应为 %v / %v", tc.err, tc.denied, tc.conflict)
		}
	}
}
