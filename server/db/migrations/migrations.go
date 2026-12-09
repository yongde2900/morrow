// Package migrations 收錄所有資料庫 migration。新增請執行 `make migrate-create name=<名稱>`。
package migrations

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"

	"github.com/uptrace/bun"
	"github.com/uptrace/bun/migrate"
)

//go:embed *.sql
var sqlFiles embed.FS

// Migrations 是所有 migration 的集合。新檔案會建立在這個檔案所在的目錄。
var Migrations = migrate.NewMigrations()

func init() {
	if err := Migrations.Discover(sqlFiles); err != nil {
		panic(err)
	}
}

// FS 回傳所有 migration 檔案；dbtest 用它計算範本資料庫的版本。
func FS() fs.FS {
	return sqlFiles
}

// Up 套用所有尚未執行的 migration。
func Up(ctx context.Context, db *bun.DB) (group *migrate.MigrationGroup, err error) {
	m, err := lockedMigrator(ctx, db)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, unlock(ctx, m)) }()
	return m.Migrate(ctx)
}

// Down 回滾最後一批 migration。
func Down(ctx context.Context, db *bun.DB) (group *migrate.MigrationGroup, err error) {
	m, err := lockedMigrator(ctx, db)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, unlock(ctx, m)) }()
	return m.Rollback(ctx)
}

func lockedMigrator(ctx context.Context, db *bun.DB) (*migrate.Migrator, error) {
	m := migrate.NewMigrator(db, Migrations)
	if err := m.Init(ctx); err != nil {
		return nil, err
	}
	if err := m.Lock(ctx); err != nil {
		return nil, err
	}
	return m, nil
}

// unlock 用不會被取消的 context 解鎖：migration 中途被中斷時鎖也要解開，否則之後每次執行都會失敗。
func unlock(ctx context.Context, m *migrate.Migrator) error {
	if err := m.Unlock(context.WithoutCancel(ctx)); err != nil {
		return fmt.Errorf("migrate: 解除鎖定: %w", err)
	}
	return nil
}
