// work-review 下架和恢復作品；管理後台完成前的暫時做法。
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/google/uuid"

	"github.com/yongde2900/morrow/server/cmd/internal/videohost"
	"github.com/yongde2900/morrow/server/internal/domain/auth"
	"github.com/yongde2900/morrow/server/internal/domain/designer"
	"github.com/yongde2900/morrow/server/internal/domain/moderation"
	"github.com/yongde2900/morrow/server/internal/domain/work"
	"github.com/yongde2900/morrow/server/internal/flow/enforcement"
	"github.com/yongde2900/morrow/server/internal/platform/db"
	"github.com/yongde2900/morrow/server/internal/platform/river"
)

const usage = "用法：work-review hide <id> <原因> | unhide <id>"

// enforcer 是下架用到的 enforcement.Service 方法，測試時換成 fake。
type enforcer interface {
	HideWork(ctx context.Context, workID uuid.UUID, reason string) error
	UnhideWork(ctx context.Context, workID uuid.UUID) error
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := connectAndRun(ctx, os.Args[1:])
	stop()
	if err != nil {
		fmt.Fprintln(os.Stderr, "work-review:", err)
		os.Exit(1)
	}
}

// connectAndRun 連上資料庫、組裝 enforcement.Service，再執行指令。
// 下架和恢復用不到 Redis，auth 不需要 Redis client。
func connectAndRun(ctx context.Context, args []string) error {
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		return errors.New("DATABASE_URL 要設定（用 make work-hide 等指令執行會自動帶入）")
	}

	video, err := videohost.New(os.Getenv)
	if err != nil {
		return err
	}
	d, err := db.Open(ctx, dbURL)
	if err != nil {
		return err
	}
	defer d.Close()

	inserter, err := river.NewInserter(d)
	if err != nil {
		return err
	}
	designerSvc := designer.NewService(d, auth.NewService(d, nil))
	workSvc := work.NewService(d, designerSvc, video, inserter)
	return run(ctx, args, enforcement.NewService(d, workSvc, moderation.NewService(d)), os.Stdout)
}

// run 解析指令並呼叫 svc，結果寫到 out。
func run(ctx context.Context, args []string, svc enforcer, out io.Writer) error {
	if len(args) == 0 {
		return errors.New(usage)
	}
	switch command, rest := args[0], args[1:]; command {
	case "hide":
		if len(rest) < 2 {
			return errors.New(usage)
		}
		id, err := parseID(rest[0])
		if err != nil {
			return err
		}
		if err := svc.HideWork(ctx, id, strings.Join(rest[1:], " ")); err != nil {
			return err
		}
		_, err = fmt.Fprintln(out, id, work.StatusHidden)
		return err
	case "unhide":
		if len(rest) != 1 {
			return errors.New(usage)
		}
		id, err := parseID(rest[0])
		if err != nil {
			return err
		}
		if err := svc.UnhideWork(ctx, id); err != nil {
			return err
		}
		_, err = fmt.Fprintln(out, id, work.StatusPublished)
		return err
	default:
		return errors.New(usage)
	}
}

func parseID(s string) (uuid.UUID, error) {
	id, err := uuid.Parse(s)
	if err != nil {
		return uuid.Nil, fmt.Errorf("作品 id %q 格式不正確。%s", s, usage)
	}
	return id, nil
}
