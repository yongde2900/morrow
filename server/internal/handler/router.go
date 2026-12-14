package handler

import (
	"fmt"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/yongde2900/morrow/server/internal/api/gen"
	"github.com/yongde2900/morrow/server/internal/domain/auth"
	"github.com/yongde2900/morrow/server/internal/domain/designer"
	"github.com/yongde2900/morrow/server/internal/flow/account"
)

// NewRouter 組裝 API：路由、請求驗證與認證 middleware、錯誤轉換。
func NewRouter(cfg Config, authSvc *auth.Service, designerSvc *designer.Service, accountSvc *account.Service) (http.Handler, error) {
	spec, err := gen.GetSpec()
	if err != nil {
		return nil, fmt.Errorf("handler: load OpenAPI spec: %w", err)
	}
	validator, err := requestValidator(spec)
	if err != nil {
		return nil, err
	}
	h := &Handler{cfg: cfg, auth: authSvc, designer: designerSvc, account: accountSvc}
	strict := gen.NewStrictHandlerWithOptions(h,
		[]gen.StrictMiddlewareFunc{authMiddleware(authSvc, protectedOperations(spec))},
		gen.StrictHTTPServerOptions{
			RequestErrorHandlerFunc:  requestErrorHandler,
			ResponseErrorHandlerFunc: responseErrorHandler,
		},
	)

	r := chi.NewRouter()
	r.Use(middleware.RequestID, accessLog, recoverPanic, limitBody(1<<20, "/dev/video/uploads/"), validator)
	return gen.HandlerFromMux(strict, r), nil
}
