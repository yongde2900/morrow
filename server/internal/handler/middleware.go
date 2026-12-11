package handler

import (
	"context"
	"net/http"
	"strings"

	"github.com/getkin/kin-openapi/openapi3"

	"github.com/yongde2900/morrow/server/internal/api/gen"
	"github.com/yongde2900/morrow/server/internal/domain/auth"
)

// authMiddleware 只處理規格上標示 bearerAuth 的 operation：驗證 token，並把 session 放進 context。
func authMiddleware(authSvc *auth.Service, protected map[string]bool) gen.StrictMiddlewareFunc {
	return func(next gen.StrictHandlerFunc, operationID string) gen.StrictHandlerFunc {
		if !protected[strings.ToLower(operationID)] {
			return next
		}
		return func(ctx context.Context, w http.ResponseWriter, r *http.Request, request any) (any, error) {
			token, ok := bearerToken(r.Header.Get("Authorization"))
			if !ok {
				return nil, auth.ErrUnauthenticated
			}
			userID, err := authSvc.Authenticate(ctx, token)
			if err != nil {
				return nil, err
			}
			return next(auth.WithSession(ctx, userID, token), w, r, request)
		}
	}
}

// bearerToken 從 Authorization header 取出 token；scheme 不分大小寫。
func bearerToken(header string) (string, bool) {
	scheme, token, ok := strings.Cut(header, " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") || token == "" {
		return "", false
	}
	return token, true
}

// protectedOperations 從 OpenAPI 規格找出需要 bearerAuth 的 operation，key 為小寫的 operationId。
// oapi-codegen 傳給 middleware 的 operationID 是 Go 名稱（例如 GetMe），所以兩邊都轉小寫比對。
func protectedOperations(spec *openapi3.T) map[string]bool {
	protected := map[string]bool{}
	for _, item := range spec.Paths.Map() {
		for _, op := range item.Operations() {
			reqs := spec.Security
			if op.Security != nil {
				reqs = *op.Security
			}
			for _, req := range reqs {
				if _, ok := req["bearerAuth"]; ok {
					protected[strings.ToLower(op.OperationID)] = true
				}
			}
		}
	}
	return protected
}
