package store

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite"
)

// OpenDB 打开本地 SQLite 数据库并执行启动 migration。
//
// 入参:
//   - ctx: 启动阶段上下文。
//   - path: SQLite 文件路径。
//
// 返回:
//   - *sql.DB: 已完成初始化的数据库连接。
//   - error: 当目录创建、数据库打开或 migration 执行失败时返回错误。
func OpenDB(ctx context.Context, path string) (*sql.DB, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, fmt.Errorf("create db directory: %w", err)
	}

	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}

	if _, err := db.ExecContext(ctx, `PRAGMA foreign_keys = ON;`); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("enable foreign keys: %w", err)
	}

	// Phase 2 先用单个启动 migration。
	// 放在这里统一执行，能保证本地运行和后续测试入口的初始化行为一致。
	if err := applyMigrations(ctx, db); err != nil {
		_ = db.Close()
		return nil, err
	}

	return db, nil
}

// applyMigrations 执行当前版本所需的启动 SQL。
func applyMigrations(ctx context.Context, db *sql.DB) error {
	migrationSQL, err := os.ReadFile(filepath.Join("migrations", "001_init.sql"))
	if err != nil {
		return fmt.Errorf("read migration 001_init.sql: %w", err)
	}

	if _, err := db.ExecContext(ctx, string(migrationSQL)); err != nil {
		return fmt.Errorf("apply migrations: %w", err)
	}

	return nil
}
