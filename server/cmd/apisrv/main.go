// apisrv 是 Morrow 的 REST API 伺服器。
package main

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"

	"github.com/yongde2900/morrow/server/cmd/internal/videohost"
	"github.com/yongde2900/morrow/server/internal/domain/auth"
	"github.com/yongde2900/morrow/server/internal/domain/designer"
	"github.com/yongde2900/morrow/server/internal/domain/work"
	"github.com/yongde2900/morrow/server/internal/flow/account"
	"github.com/yongde2900/morrow/server/internal/handler"
	"github.com/yongde2900/morrow/server/internal/platform/db"
	"github.com/yongde2900/morrow/server/internal/platform/logctx"
	"github.com/yongde2900/morrow/server/internal/platform/redis"
	"github.com/yongde2900/morrow/server/internal/platform/river"
)

func main() {
	slog.SetDefault(logctx.New(os.Stderr))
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

	video, err := videohost.New(os.Getenv)
	if err != nil {
		return err
	}
	// 影片服務是 Cloudflare 時，webhook 的簽章密鑰必填，否則任何人都能偽造轉檔結果。
	webhookSecret := os.Getenv("CLOUDFLARE_STREAM_WEBHOOK_SECRET")
	if os.Getenv("VIDEO_HOST") == "cloudflare" && webhookSecret == "" {
		return errors.New("VIDEO_HOST=cloudflare 需要設定 CLOUDFLARE_STREAM_WEBHOOK_SECRET")
	}
	inserter, err := river.NewInserter(database)
	if err != nil {
		return err
	}

	authSvc := auth.NewService(database, rdb)
	designerSvc := designer.NewService(database, authSvc)
	router, err := handler.NewRouter(handler.Config{
		MinSupportedAppVersion: cmp.Or(os.Getenv("MIN_APP_VERSION"), "1.0.0"),
		LatestAppVersion:       cmp.Or(os.Getenv("LATEST_APP_VERSION"), "1.0.0"),
		VideoWebhookSecret:     webhookSecret,
	}, handler.Deps{
		Auth:     authSvc,
		Designer: designerSvc,
		Account:  account.NewService(authSvc, designerSvc, 0),
		Work:     work.NewService(database, designerSvc, video, inserter),
	})
	if err != nil {
		return err
	}

	addr := ":" + cmp.Or(os.Getenv("PORT"), "8080")
	slog.Info("apisrv listening", "addr", addr)
	return http.ListenAndServe(addr, router)
}
