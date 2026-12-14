package otel

import (
	"fmt"
	"slices"
	"strings"
	"sync/atomic"
)

// instrumentEnv 是「额外埋点」的允许名单, 逗号分隔, 如 db,redis,metrics。
//
// 入站 / 出站 HTTP 的链路与日志始终随 OTLP 端点开启; 这里管的是量大、要按环境逐步放开的几项。
// 默认空 = 一项不开 (引入这个开关前的行为), 先在 dev 开、看过量再决定生产。
//
// Go 的 OTel 没有「按埋点开关」的标准环境变量, 所以用本项目的变量; 只在本包解析这一处,
// 各埋点点位 (pkg/gormdb、pkg/cache) 经 InstrumentationEnabled 查询, 不各自读环境变量。
const instrumentEnv = "GEASS_OTEL_INSTRUMENT"

// Instrumentation 是一项可开关的额外埋点。
type Instrumentation string

const (
	// InstrumentDB 给每条数据库语句开一段 client span (pkg/gormdb)。
	InstrumentDB Instrumentation = "db"
	// InstrumentRedis 给每条 Redis 命令开一段 client span (pkg/cache)。
	InstrumentRedis Instrumentation = "redis"
	// InstrumentMetrics 上报指标: Go 运行时与数据库连接池。
	InstrumentMetrics Instrumentation = "metrics"
)

// knownInstrumentations 是允许名单里能写的全部项 (只在这里列一次)。
var knownInstrumentations = []Instrumentation{InstrumentDB, InstrumentRedis, InstrumentMetrics}

// instrumentationSet 是一次 Init 决定开启的项。
type instrumentationSet map[Instrumentation]bool

// activeInstrumentations 由 Init 写入; Init 之前 (测试、没调 Init 的程序) 为空 = 全关。
var activeInstrumentations atomic.Pointer[instrumentationSet]

// InstrumentationEnabled 报告某项额外埋点是否开启。
//
// 由 Init 按 GEASS_OTEL_INSTRUMENT 与 OTLP 端点决定: 没配端点时一律关 (开了也没处送)。
// 各埋点点位在构造时查询一次; 所以 Init 必须先于它们调用 (各 cmd 的 main 本来就是这个顺序)。
func InstrumentationEnabled(i Instrumentation) bool {
	set := activeInstrumentations.Load()
	return set != nil && (*set)[i]
}

func setInstrumentations(set instrumentationSet) {
	activeInstrumentations.Store(&set)
}

// parseInstrumentations 解析允许名单: 忽略空白与空项, 不区分大小写, 重复无害。
//
// 未知项返回错误 —— 与日志级别写错时回退默认不同, 这里写错若静默当成「没开」,
// 症状与「开了但没有数据」一模一样, 不会有人发现; 所以让 Init 报错、服务拒绝启动。
func parseInstrumentations(raw string) (instrumentationSet, error) {
	set := instrumentationSet{}
	for _, item := range strings.Split(raw, ",") {
		name := Instrumentation(strings.ToLower(strings.TrimSpace(item)))
		if name == "" {
			continue
		}
		if !slices.Contains(knownInstrumentations, name) {
			return nil, fmt.Errorf("%s 含未知项 %q (可写: %s)", instrumentEnv, name, instrumentationNames(knownInstrumentations))
		}
		set[name] = true
	}
	return set, nil
}

// names 按 knownInstrumentations 的顺序列出开启的项 (启动日志用)。
func (s instrumentationSet) names() string {
	var on []Instrumentation
	for _, i := range knownInstrumentations {
		if s[i] {
			on = append(on, i)
		}
	}
	if len(on) == 0 {
		return "无"
	}
	return instrumentationNames(on)
}

func instrumentationNames(list []Instrumentation) string {
	parts := make([]string, len(list))
	for i, item := range list {
		parts[i] = string(item)
	}
	return strings.Join(parts, ",")
}
