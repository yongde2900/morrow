// apisrv 是 Morrow 的 REST API 伺服器。
package main

import (
	"cmp"
	"log/slog"
	"net/http"
	"os"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/yongde2900/morrow/server/internal/api/gen"
	"github.com/yongde2900/morrow/server/internal/handler"
)

func main() {
	h := handler.New(handler.Config{
		MinSupportedAppVersion: cmp.Or(os.Getenv("MIN_APP_VERSION"), "1.0.0"),
		LatestAppVersion:       cmp.Or(os.Getenv("LATEST_APP_VERSION"), "1.0.0"),
	})

	r := chi.NewRouter()
	r.Use(middleware.RequestID, middleware.Recoverer)
	gen.HandlerFromMux(gen.NewStrictHandler(h, nil), r)

	addr := ":" + cmp.Or(os.Getenv("PORT"), "8080")
	slog.Info("apisrv listening", "addr", addr)
	if err := http.ListenAndServe(addr, r); err != nil {
		slog.Error("apisrv stopped", "err", err)
		os.Exit(1)
	}
}
