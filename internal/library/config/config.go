// Package config 是 library 服务的运行时配置加载。
package config

import (
	"fmt"

	"github.com/caarlos0/env/v11"
)

type Config struct {
	// ⚠️ 9007 —— 9005 是 gateway 的 gRPC, 9006 已被 diary 占过。
	GRPCPort string `env:"GEASS_LIBRARY_GRPC_PORT" envDefault:":9007"`

	// ⛔ 无默认值 + required: 忘配时启动即炸, 优于默默连了个错库。
	DBDSN string `env:"GEASS_LIBRARY_DB_DSN,required"`

	// 下游: media 取最新集数, history 取已看集数, favorite 供 auto 片单
	MediaGRPCURL    string `env:"GEASS_MEDIA_GRPC_URL"    envDefault:"http://localhost:9002"`
	HistoryGRPCURL  string `env:"GEASS_HISTORY_GRPC_URL"  envDefault:"http://localhost:9003"`
	FavoriteGRPCURL string `env:"GEASS_FAVORITE_GRPC_URL" envDefault:"http://localhost:9004"`

	ServerKind string `env:"GEASS_LIBRARY_SERVER_KIND" envDefault:"nethttp"`
}

// LoadConfig 从环境变量解析 Config。
func LoadConfig() (Config, error) {
	cfg := Config{}
	if err := env.Parse(&cfg); err != nil {
		return cfg, fmt.Errorf("解析 library 配置失败: %w", err)
	}
	return cfg, nil
}
