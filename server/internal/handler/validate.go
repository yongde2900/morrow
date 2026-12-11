package handler

import (
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers/gorillamux"
)

// requestValidator 在 strict handler 之前依 OpenAPI 規格檢查請求：必填欄位、型別、enum、Content-Type、JSON 格式。
// 認證交給 authMiddleware；規格上沒有的路徑或方法放行，由 chi 回 404／405。
func requestValidator(spec *openapi3.T) (func(http.Handler) http.Handler, error) {
	// 清掉 servers，路由比對才不受 host 影響。複製一份，不改到呼叫端的規格。
	hostless := *spec
	hostless.Servers = nil
	router, err := gorillamux.NewRouter(&hostless)
	if err != nil {
		return nil, fmt.Errorf("handler: build request validation router: %w", err)
	}
	options := &openapi3filter.Options{AuthenticationFunc: openapi3filter.NoopAuthenticationFunc}
	// 預設的錯誤訊息附上送來的值（可能是明文密碼），而錯誤會寫進 log，所以只留路徑和原因。
	// 回傳空字串會退回預設訊息，所以一定要回非空字串。
	options.WithCustomSchemaErrorFunc(func(err *openapi3.SchemaError) string {
		return fmt.Sprintf("at /%s: %s", strings.Join(err.JSONPointer(), "/"), err.Reason)
	})

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			route, pathParams, err := router.FindRoute(r)
			if err != nil {
				next.ServeHTTP(w, r)
				return
			}
			// ValidateRequest 讀完 body 後會放回 r.Body，下一層照常解碼。
			if err := openapi3filter.ValidateRequest(r.Context(), &openapi3filter.RequestValidationInput{
				Request:    r,
				PathParams: pathParams,
				Route:      route,
				Options:    options,
			}); err != nil {
				slog.InfoContext(r.Context(), "bad request", "path", r.URL.Path, "err", err)
				writeProblem(w, http.StatusBadRequest, "BAD_REQUEST", "請求格式不正確")
				return
			}
			next.ServeHTTP(w, r)
		})
	}, nil
}
