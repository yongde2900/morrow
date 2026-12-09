// dbmigrate 管理資料庫 migration：up、down、status、create。
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/uptrace/bun/migrate"

	"github.com/yongde2900/morrow/server/db/migrations"
	"github.com/yongde2900/morrow/server/internal/platform/db"
)

const usage = "用法：dbmigrate up | down | status | create <名稱>"

func main() {
	// Ctrl-C / SIGTERM 轉成 context 取消：進行中的 migration 會 rollback，鎖也會在 migrations.Up/Down 裡解開。
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := run(ctx, os.Args[1:])
	stop()
	if err != nil {
		fmt.Fprintln(os.Stderr, "dbmigrate:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return errors.New(usage)
	}
	if args[0] == "create" {
		if len(args) != 2 {
			return errors.New(usage)
		}
		return create(ctx, args[1])
	}
	if len(args) != 1 {
		return errors.New(usage)
	}
	switch args[0] {
	case "up", "down", "status":
	default:
		return errors.New(usage)
	}

	url := os.Getenv("DATABASE_URL")
	if url == "" {
		return errors.New("DATABASE_URL 未設定")
	}
	d, err := db.Open(ctx, url)
	if err != nil {
		return err
	}
	defer d.Close()

	switch args[0] {
	case "up":
		group, err := migrations.Up(ctx, d.Bun())
		if err != nil {
			return err
		}
		report("已套用", group)
	case "down":
		group, err := migrations.Down(ctx, d.Bun())
		if err != nil {
			return err
		}
		report("已回滾", group)
	case "status":
		return status(ctx, d)
	default:
		return errors.New(usage)
	}
	return nil
}

// create 在 server/db/migrations/ 建立一對空的交易式 migration 檔案，不需要連資料庫。
func create(ctx context.Context, name string) error {
	files, err := migrate.NewMigrator(nil, migrations.Migrations).CreateTxSQLMigrations(ctx, name)
	if err != nil {
		return err
	}
	for _, f := range files {
		fmt.Println("已建立", f.Path)
	}
	return nil
}

func status(ctx context.Context, d *db.DB) error {
	m := migrate.NewMigrator(d.Bun(), migrations.Migrations)
	if err := m.Init(ctx); err != nil {
		return err
	}
	ms, err := m.MigrationsWithStatus(ctx)
	if err != nil {
		return err
	}
	fmt.Println("已套用：", ms.Applied())
	fmt.Println("未套用：", ms.Unapplied())
	return nil
}

func report(action string, group *migrate.MigrationGroup) {
	if group.IsZero() {
		fmt.Println("沒有需要處理的 migration")
		return
	}
	fmt.Println(action, group)
}
