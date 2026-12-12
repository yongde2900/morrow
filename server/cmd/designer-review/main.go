// designer-review 列出、核准、駁回設計師申請；管理後台完成前的暫時做法。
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

	"github.com/yongde2900/morrow/server/internal/domain/auth"
	"github.com/yongde2900/morrow/server/internal/domain/designer"
	"github.com/yongde2900/morrow/server/internal/platform/db"
	"github.com/yongde2900/morrow/server/internal/platform/redis"
)

const usage = "用法：designer-review list | approve <id> | reject <id> <原因>"

// reviewer 是審核用到的 designer.Service 方法，測試時換成 fake。
type reviewer interface {
	ListPending(ctx context.Context) ([]designer.Application, error)
	Approve(ctx context.Context, applicationID uuid.UUID) (*designer.Application, error)
	Reject(ctx context.Context, applicationID uuid.UUID, reason string) (*designer.Application, error)
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := connectAndRun(ctx, os.Args[1:])
	stop()
	if err != nil {
		fmt.Fprintln(os.Stderr, "designer-review:", err)
		os.Exit(1)
	}
}

// connectAndRun 連上資料庫和 Redis、組裝 designer.Service，再執行指令。
func connectAndRun(ctx context.Context, args []string) error {
	dbURL, redisURL := os.Getenv("DATABASE_URL"), os.Getenv("REDIS_URL")
	if dbURL == "" || redisURL == "" {
		return errors.New("DATABASE_URL 和 REDIS_URL 都要設定（用 make designer-applications 等指令執行會自動帶入）")
	}

	d, err := db.Open(ctx, dbURL)
	if err != nil {
		return err
	}
	defer d.Close()

	rdb, err := redis.Open(ctx, redisURL)
	if err != nil {
		return err
	}
	defer rdb.Close()

	return run(ctx, args, designer.NewService(d, auth.NewService(d, rdb)), os.Stdout)
}

// run 解析指令並呼叫 svc，結果寫到 out。
func run(ctx context.Context, args []string, svc reviewer, out io.Writer) error {
	if len(args) == 0 {
		return errors.New(usage)
	}
	switch command, rest := args[0], args[1:]; command {
	case "list":
		if len(rest) != 0 {
			return errors.New(usage)
		}
		return list(ctx, svc, out)
	case "approve":
		if len(rest) != 1 {
			return errors.New(usage)
		}
		id, err := parseID(rest[0])
		if err != nil {
			return err
		}
		return reportReview(out)(svc.Approve(ctx, id))
	case "reject":
		if len(rest) < 2 {
			return errors.New(usage)
		}
		id, err := parseID(rest[0])
		if err != nil {
			return err
		}
		return reportReview(out)(svc.Reject(ctx, id, strings.Join(rest[1:], " ")))
	default:
		return errors.New(usage)
	}
}

func parseID(s string) (uuid.UUID, error) {
	id, err := uuid.Parse(s)
	if err != nil {
		return uuid.Nil, fmt.Errorf("申請 id %q 格式不正確。%s", s, usage)
	}
	return id, nil
}

// list 每筆審核中的申請輸出一行。
func list(ctx context.Context, svc reviewer, out io.Writer) error {
	apps, err := svc.ListPending(ctx)
	if err != nil {
		return err
	}
	if len(apps) == 0 {
		_, err := fmt.Fprintln(out, "沒有審核中的申請")
		return err
	}
	for _, a := range apps {
		skills := make([]string, len(a.Skills))
		for i, s := range a.Skills {
			skills[i] = string(s)
		}
		// 稱呼和店家是申請人自由填寫的，用 %q 避免換行或控制字元偽造輸出。
		if _, err := fmt.Fprintf(out, "%s  稱呼=%q  店家=%q  IG=%s  擅長=%s\n",
			a.ID, a.DisplayName, a.ShopName, a.Instagram, strings.Join(skills, ",")); err != nil {
			return err
		}
	}
	return nil
}

// reportReview 回傳一個函式，把審核結果寫成一行。
func reportReview(out io.Writer) func(*designer.Application, error) error {
	return func(a *designer.Application, err error) error {
		if err != nil {
			return err
		}
		_, err = fmt.Fprintln(out, a.ID, a.Status)
		return err
	}
}
