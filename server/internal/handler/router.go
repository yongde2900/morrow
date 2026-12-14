package handler

import (
	"fmt"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/yongde2900/morrow/server/internal/api/gen"
)

// NewRouter 組裝 API：路由、請求驗證與認證 middleware、錯誤轉換。
func NewRouter(cfg Config, deps Deps) (http.Handler, error) {
	spec, err := gen.GetSpec()
	if err != nil {
		return nil, fmt.Errorf("handler: load OpenAPI spec: %w", err)
	}
	validator, err := requestValidator(spec)
	if err != nil {
		return nil, err
	}
	h := &Handler{cfg: cfg, auth: deps.Auth, designer: deps.Designer, account: deps.Account, work: deps.Work}
	strict := gen.NewStrictHandlerWithOptions(h,
		[]gen.StrictMiddlewareFunc{authMiddleware(deps.Auth, protectedOperations(spec))},
		gen.StrictHTTPServerOptions{
			RequestErrorHandlerFunc:  requestErrorHandler,
			ResponseErrorHandlerFunc: responseErrorHandler,
		},
	)

	r := chi.NewRouter()
	r.Use(middleware.RequestID, accessLog, recoverPanic, limitBody(1<<20, "/dev/video/uploads/"), validator)
	gen.HandlerFromMux(strict, r)
	// 下面這些路由不在規格裡：webhook 由影片服務呼叫，用簽章驗證，不用 token。
	if cfg.VideoWebhookSecret != "" {
		r.Post("/webhooks/video", h.videoWebhook)
	}
	if cfg.DevVideo != nil {
		r.Handle("/dev/video/*", cfg.DevVideo)
	}
	return r, nil
}
