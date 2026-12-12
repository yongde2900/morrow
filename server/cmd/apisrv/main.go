// apisrv 是 Morrow 的 REST API 伺服器。
package main

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"

	"github.com/yongde2900/morrow/server/internal/domain/auth"
	"github.com/yongde2900/morrow/server/internal/domain/designer"
	"github.com/yongde2900/morrow/server/internal/flow/account"
	"github.com/yongde2900/morrow/server/internal/handler"
	"github.com/yongde2900/morrow/server/internal/platform/db"
	"github.com/yongde2900/morrow/server/internal/platform/logctx"
	"github.com/yongde2900/morrow/server/internal/platform/redis"
)

func main() {
	slog.SetDefault(slog.New(logctx.NewHandler(slog.NewTextHandler(os.Stderr, nil))))
	if err := run(context.Background()); err != nil {
		slog.Error("apisrv stopped", "err", err)
		os.Exit(1)
	}
}

func run(ctx context.Context) error {
	dbURL, redisURL := os.Getenv("DATABASE_URL"), os.Getenv("REDIS_URL")
	if dbURL == "" || redisURL == "" {
		return errors.New("DATABASE_URL 和 REDIS_URL 都要設定（用 make api 啟動會自動帶入）")
	}

	database, err := db.Open(ctx, dbURL)
	if err != nil {
		return err
	}
	defer database.Close()

	rdb, err := redis.Open(ctx, redisURL)
	if err != nil {
		return err
	}
	defer rdb.Close()

	authSvc, designerSvc := auth.NewService(database, rdb), designer.NewService(database)
	router, err := handler.NewRouter(handler.Config{
		MinSupportedAppVersion: cmp.Or(os.Getenv("MIN_APP_VERSION"), "1.0.0"),
		LatestAppVersion:       cmp.Or(os.Getenv("LATEST_APP_VERSION"), "1.0.0"),
	}, authSvc, designerSvc, account.NewService(authSvc, designerSvc, 0))
	if err != nil {
		return err
	}

	addr := ":" + cmp.Or(os.Getenv("PORT"), "8080")
	slog.Info("apisrv listening", "addr", addr)
	return http.ListenAndServe(addr, router)
}
