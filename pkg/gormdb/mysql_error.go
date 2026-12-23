package gormdb

import (
	"errors"
	"slices"

	mysqldriver "github.com/go-sql-driver/mysql"
)

// 按错误号认数据库报的错。业务代码用这几个函数, 不直接依赖驱动的错误类型。

// 没有权限做这件事 (连库账号的授权不够, 或整个库是只读的)。
var writeDeniedCodes = []uint16{
	1044, // 对这个库没有权限
	1142, // 对这张表没有这种语句的权限
	1143, // 对这一列没有权限
	1227, // 缺少需要的权限
	1290, // MySQL 以只读方式运行
	1836, // 只读模式
	8121, // TiDB: 权限检查没通过
}

// 与另一个事务撞上, 整个事务已经回滚, 从头再来一次就行。
var transactionConflictCodes = []uint16{
	1213, // 死锁
	9007, // TiDB: 写冲突
	8002, // TiDB: SELECT FOR UPDATE 的写冲突
}

// IsWriteDenied 这个连库账号没有执行这条语句的权限。
func IsWriteDenied(err error) bool { return hasMySQLCode(err, writeDeniedCodes) }

// IsTransactionConflict 事务因为与别的事务冲突被回滚, 重做整个事务可能成功。
func IsTransactionConflict(err error) bool { return hasMySQLCode(err, transactionConflictCodes) }

func hasMySQLCode(err error, codes []uint16) bool {
	var mysqlErr *mysqldriver.MySQLError
	return errors.As(err, &mysqlErr) && slices.Contains(codes, mysqlErr.Number)
}
