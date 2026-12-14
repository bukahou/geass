package gormdb

import (
	"net"
	"strconv"

	"go.opentelemetry.io/otel/attribute"
	semconv "go.opentelemetry.io/otel/semconv/v1.43.0"
	"go.opentelemetry.io/otel/trace"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/plugin/opentelemetry/tracing"
)

// dbTarget 是连的哪个库: 地址、端口、库名 (取自方言已解析好的 DSN, 不含凭据)。
type dbTarget struct {
	host string
	port int // 0 = 未知
	name string
}

// dbTargetOf 从 MySQL 方言解析好的 DSNConfig 取地址与库名 (⛔ 不自己切 DSN 字符串)。
// 取不到的项留空: 段上就不带那个属性, 池名里写 unknown, 不编。
func dbTargetOf(d gorm.Dialector) dbTarget {
	md, ok := d.(*mysql.Dialector)
	if !ok || md.Config == nil || md.DSNConfig == nil {
		return dbTarget{}
	}
	t := dbTarget{name: md.DSNConfig.DBName}
	host, port, err := net.SplitHostPort(md.DSNConfig.Addr)
	if err != nil {
		// 不带端口的地址 (unix socket 等): 整个当地址
		t.host = md.DSNConfig.Addr
		return t
	}
	t.host = host
	if p, err := strconv.Atoi(port); err == nil {
		t.port = p
	}
	return t
}

// poolName 按语义约定推荐的格式「server.address:server.port/db.namespace」命名连接池。
func (t dbTarget) poolName() string {
	if t.host == "" && t.name == "" {
		return "unknown"
	}
	addr := t.host
	if t.port != 0 {
		addr = net.JoinHostPort(t.host, strconv.Itoa(t.port))
	}
	return addr + "/" + t.name
}

// attributes 是每段数据库段都带的库与地址属性 (语义约定 db.namespace / server.address / server.port)。
func (t dbTarget) attributes() []attribute.KeyValue {
	var attrs []attribute.KeyValue
	if t.name != "" {
		attrs = append(attrs, semconv.DBNamespace(t.name))
	}
	if t.host != "" {
		attrs = append(attrs, semconv.ServerAddress(t.host))
	}
	if t.port != 0 {
		attrs = append(attrs, semconv.ServerPort(t.port))
	}
	return attrs
}

// newTracingPlugin 装配 GORM 官方的 OpenTelemetry 插件: 每条语句一段 client span。
//
//   - WithoutQueryVariables: ⚠️ 插件默认把参数值代入 db.query.text, 参数里有用户输入, 必须关
//   - WithoutMetrics: 插件自带的连接池指标名是 go.sql.* (不是语义约定), 连接池由 registerPoolMetrics 按约定报
//   - 地址: 插件只在给了 WithServerAddressProvider 时写 server.address (一个整串);
//     约定里地址与端口是两个属性, 所以不给 provider, 由 dbTarget 经 WithAttributes 分开写
func newTracingPlugin(tp trace.TracerProvider, target dbTarget) gorm.Plugin {
	return tracing.NewPlugin(
		tracing.WithTracerProvider(tp),
		tracing.WithoutQueryVariables(),
		tracing.WithoutMetrics(),
		tracing.WithAttributes(target.attributes()...),
	)
}
