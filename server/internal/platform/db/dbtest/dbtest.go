// Package dbtest 提供測試用的 Postgres 資料庫：所有測試共用一個範本資料庫，每個測試從範本複製一份獨立的資料庫。
package dbtest

import (
	"cmp"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/yongde2900/morrow/server/db/migrations"
	"github.com/yongde2900/morrow/server/internal/platform/db"
)

const defaultURL = "postgres://morrow:morrow@localhost:5432/morrow?sslmode=disable"

// templateLockKey 是建立範本時使用的 advisory lock，避免不同 package 的測試同時建立範本。
const templateLockKey int64 = 2026120901

// New 回傳一個專屬於這個測試、已套用所有 migration 的資料庫，測試結束時自動刪除。
func New(t *testing.T) *db.DB {
	t.Helper()
	ctx := context.Background()
	adminURL := cmp.Or(os.Getenv("TEST_DATABASE_URL"), defaultURL)

	admin, err := pgx.Connect(ctx, adminURL)
	if err != nil {
		t.Fatalf("dbtest: 連不上測試資料庫（%v），請先執行 make db-up", err)
	}
	defer admin.Close(ctx)

	tpl, err := ensureTemplate(ctx, admin, adminURL)
	if err != nil {
		t.Fatalf("dbtest: 準備範本資料庫: %v", err)
	}

	name := "test_" + strings.ToLower(rand.Text()[:12])
	if _, err := admin.Exec(ctx, fmt.Sprintf("CREATE DATABASE %s TEMPLATE %s", name, tpl)); err != nil {
		t.Fatalf("dbtest: 建立測試資料庫: %v", err)
	}

	var d *db.DB
	t.Cleanup(func() {
		if d != nil {
			d.Close()
		}
		ctx := context.Background()
		c, err := pgx.Connect(ctx, adminURL)
		if err != nil {
			t.Errorf("dbtest: 刪除 %s 時連線失敗: %v", name, err)
			return
		}
		defer c.Close(ctx)
		if _, err := c.Exec(ctx, fmt.Sprintf("DROP DATABASE IF EXISTS %s WITH (FORCE)", name)); err != nil {
			t.Errorf("dbtest: 刪除 %s: %v", name, err)
		}
	})

	testURL, err := withDatabase(adminURL, name)
	if err != nil {
		t.Fatalf("dbtest: %v", err)
	}
	d, err = db.Open(ctx, testURL)
	if err != nil {
		t.Fatalf("dbtest: 連線測試資料庫: %v", err)
	}
	return d
}

// ensureTemplate 確保目前 migration 版本的範本資料庫存在，回傳它的名稱。
// 範本先建在暫時的名稱，套用完 migration 才改名，所以中途失敗的範本不會被拿來用。
func ensureTemplate(ctx context.Context, admin *pgx.Conn, adminURL string) (string, error) {
	name, err := templateName()
	if err != nil {
		return "", err
	}

	if _, err := admin.Exec(ctx, "SELECT pg_advisory_lock($1)", templateLockKey); err != nil {
		return "", fmt.Errorf("取得 advisory lock: %w", err)
	}
	defer admin.Exec(context.Background(), "SELECT pg_advisory_unlock($1)", templateLockKey) //nolint:errcheck

	var exists bool
	if err := admin.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM pg_database WHERE datname = $1)", name).Scan(&exists); err != nil {
		return "", err
	}
	if exists {
		return name, nil
	}

	build := name + "_build"
	if _, err := admin.Exec(ctx, fmt.Sprintf("DROP DATABASE IF EXISTS %s WITH (FORCE)", build)); err != nil {
		return "", err
	}
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+build); err != nil {
		return "", err
	}
	buildURL, err := withDatabase(adminURL, build)
	if err != nil {
		return "", err
	}
	if err := migrateDatabase(ctx, buildURL); err != nil {
		return "", fmt.Errorf("套用 migration: %w", err)
	}
	// 複製範本時不能有其他連線連到範本，migrateDatabase 已經關閉自己的連線。
	if _, err := admin.Exec(ctx, fmt.Sprintf("ALTER DATABASE %s RENAME TO %s", build, name)); err != nil {
		return "", err
	}
	return name, nil
}

func migrateDatabase(ctx context.Context, url string) error {
	d, err := db.Open(ctx, url)
	if err != nil {
		return err
	}
	defer d.Close()
	_, err = migrations.Up(ctx, d.Bun())
	return err
}

// templateName 依所有 migration 檔名和內容的 SHA-256 決定範本名稱；migration 有變動就會用新的範本。
func templateName() (string, error) {
	h := sha256.New()
	err := fs.WalkDir(migrations.FS(), ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		content, err := fs.ReadFile(migrations.FS(), path)
		if err != nil {
			return err
		}
		fmt.Fprintf(h, "%s\x00%d\x00", path, len(content))
		h.Write(content)
		return nil
	})
	if err != nil {
		return "", err
	}
	return "morrow_tpl_" + hex.EncodeToString(h.Sum(nil))[:8], nil
}

func withDatabase(rawURL, name string) (string, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return "", fmt.Errorf("解析連線字串: %w", err)
	}
	u.Path = "/" + name
	return u.String(), nil
}
