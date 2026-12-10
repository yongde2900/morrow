package handler

import (
	"fmt"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/yongde2900/morrow/server/internal/api/gen"
	"github.com/yongde2900/morrow/server/internal/auth"
)

// NewRouter 組裝 API：路由、認證 middleware、錯誤轉換。
func NewRouter(cfg Config, authSvc *auth.Service) (http.Handler, error) {
	spec, err := gen.GetSwagger()
	if err != nil {
		return nil, fmt.Errorf("handler: load OpenAPI spec: %w", err)
	}
	h := &Handler{cfg: cfg, auth: authSvc}
	strict := gen.NewStrictHandlerWithOptions(h,
		[]gen.StrictMiddlewareFunc{authMiddleware(authSvc, protectedOperations(spec))},
		gen.StrictHTTPServerOptions{
			RequestErrorHandlerFunc:  requestErrorHandler,
			ResponseErrorHandlerFunc: responseErrorHandler,
		},
	)

	r := chi.NewRouter()
	r.Use(middleware.RequestID, middleware.Recoverer)
	return gen.HandlerFromMux(strict, r), nil
}
