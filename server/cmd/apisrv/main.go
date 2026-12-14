// apisrv 是 Morrow 的 REST API 伺服器。
package main

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/hex"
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
	"github.com/yongde2900/morrow/server/internal/platform/localvideo"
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

	webhookSecret := os.Getenv("CLOUDFLARE_STREAM_WEBHOOK_SECRET")
	env := os.Getenv
	// 本機影片服務每次啟動隨機產生簽章密鑰，同時給它發 webhook 和 handler 驗證用。
	if os.Getenv("VIDEO_HOST") == "local" {
		webhookSecret, err = randomSecret()
		if err != nil {
			return err
		}
		env = func(name string) string {
			if name == "LOCAL_VIDEO_WEBHOOK_SECRET" {
				return webhookSecret
			}
			return os.Getenv(name)
		}
	}
	video, err := videohost.New(env)
	if err != nil {
		return err
	}
	// 影片服務是 Cloudflare 時，webhook 的簽章密鑰必填，否則任何人都能偽造轉檔結果。
	if os.Getenv("VIDEO_HOST") == "cloudflare" && webhookSecret == "" {
		return errors.New("VIDEO_HOST=cloudflare 需要設定 CLOUDFLARE_STREAM_WEBHOOK_SECRET")
	}
	var devVideo http.Handler
	if local, ok := video.(*localvideo.Host); ok {
		devVideo = local.Handler()
		go local.Run(ctx)
	}
	inserter, err := river.NewInserter(database)
	if err != nil {
		return err
	}

	authSvc := auth.NewService(database, rdb)
	designerSvc := designer.NewService(database, authSvc)
	workSvc := work.NewService(database, designerSvc, video, inserter)
	router, err := handler.NewRouter(handler.Config{
		MinSupportedAppVersion: cmp.Or(os.Getenv("MIN_APP_VERSION"), "1.0.0"),
		LatestAppVersion:       cmp.Or(os.Getenv("LATEST_APP_VERSION"), "1.0.0"),
		VideoWebhookSecret:     webhookSecret,
		DevVideo:               devVideo,
	}, handler.Deps{
		Auth:     authSvc,
		Designer: designerSvc,
		Account:  account.NewService(authSvc, designerSvc, workSvc, 0),
		Work:     workSvc,
	})
	if err != nil {
		return err
	}

	addr := ":" + cmp.Or(os.Getenv("PORT"), "8080")
	slog.Info("apisrv listening", "addr", addr)
	return http.ListenAndServe(addr, router)
}

func randomSecret() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
