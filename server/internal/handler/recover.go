package handler

import (
	"log/slog"
	"net/http"
	"runtime/debug"
)

// recoverPanic 把 panic 記進 log 並回 500。不用 chi 的 Recoverer：它直接寫 stderr，不經過 slog。
func recoverPanic(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			value := recover()
			if value == nil {
				return
			}
			// http.ErrAbortHandler 是刻意中斷回應，不記錄，交給 net/http 處理。
			if value == http.ErrAbortHandler {
				panic(value)
			}
			slog.ErrorContext(r.Context(), "panic", "panic", value, "stack", string(debug.Stack()))
			writeInternalError(w)
		}()
		next.ServeHTTP(w, r)
	})
}
