// Package config 负责从环境变量加载服务配置。
// 必需：DB_PATH；可选：PORT（默认 8080）、LOG_LEVEL、JOB_INTERVAL_MS。
package config

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

// Config 服务运行配置。
type Config struct {
	Port                    int           // HTTP 监听端口（PORT）
	DBPath                  string        // SQLite 文件路径（DB_PATH，禁止 :memory:）
	LogLevel                string        // 日志级别（LOG_LEVEL）
	JobInterval             time.Duration // 作业调度周期（JOB_INTERVAL_MS）
	ShutdownTimeout         time.Duration // 优雅关闭超时
	TransferImminentHours   int           // 转场临期阈值（小时）
	DisinfectionExpireHours int           // 消毒临期查询默认阈值（小时）
}

// Load 从环境变量读取配置并做合法性校验。
func Load() (Config, error) {
	cfg := Config{
		Port:                    8080,
		LogLevel:                "info",
		JobInterval:             2 * time.Second,
		ShutdownTimeout:         10 * time.Second,
		TransferImminentHours:   48,
		DisinfectionExpireHours: 72,
	}

	if v := os.Getenv("PORT"); v != "" {
		p, err := strconv.Atoi(v)
		if err != nil || p <= 0 || p > 65535 {
			return Config{}, fmt.Errorf("PORT 非法: %q", v)
		}
		cfg.Port = p
	}

	cfg.DBPath = os.Getenv("DB_PATH")
	if cfg.DBPath == "" {
		return Config{}, fmt.Errorf("必须设置 DB_PATH 指向 SQLite 文件")
	}
	if cfg.DBPath == ":memory:" {
		return Config{}, fmt.Errorf("DB_PATH 不允许使用 :memory:，必须持久化到文件")
	}

	if v := os.Getenv("LOG_LEVEL"); v != "" {
		cfg.LogLevel = v
	}

	if v := os.Getenv("JOB_INTERVAL_MS"); v != "" {
		ms, err := strconv.Atoi(v)
		if err != nil || ms < 100 {
			return Config{}, fmt.Errorf("JOB_INTERVAL_MS 非法: %q", v)
		}
		cfg.JobInterval = time.Duration(ms) * time.Millisecond
	}

	if v := os.Getenv("SHUTDOWN_TIMEOUT_SEC"); v != "" {
		sec, err := strconv.Atoi(v)
		if err != nil || sec <= 0 {
			return Config{}, fmt.Errorf("SHUTDOWN_TIMEOUT_SEC 非法: %q", v)
		}
		cfg.ShutdownTimeout = time.Duration(sec) * time.Second
	}

	return cfg, nil
}
