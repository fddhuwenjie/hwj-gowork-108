// Package sqlite 提供基于 database/sql 与嵌入式 SQLite（modernc.org/sqlite，
// 纯 Go、无 CGO）的持久化实现。数据库文件持久化到 DB_PATH，禁止 :memory:。
package sqlite

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite" // 注册 "sqlite" 驱动
)

// Open 打开（必要时创建）SQLite 数据库文件并设置 WAL 等 pragma。
// 单连接（MaxOpenConns=1）串行化写入，配合 busy_timeout 避免 SQLITE_BUSY。
func Open(path string) (*sql.DB, error) {
	if path == "" || path == ":memory:" {
		return nil, fmt.Errorf("数据库路径必须指向真实文件，不允许 :memory:")
	}
	if dir := filepath.Dir(path); dir != "." && dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, fmt.Errorf("创建数据库目录失败: %w", err)
		}
	}
	dsn := fmt.Sprintf("file:%s?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)&_pragma=synchronous(NORMAL)", path)
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("打开数据库失败: %w", err)
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, fmt.Errorf("连接数据库失败: %w", err)
	}
	return db, nil
}
