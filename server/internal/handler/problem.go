package handler

import (
	"encoding/json"
	"errors"
	"log/slog"
	"maps"
	"net/http"

	"github.com/yongde2900/morrow/server/internal/api/gen"
	"github.com/yongde2900/morrow/server/internal/apperr"
)

// handler 自己產生的錯誤；用 apperr.New 定義，錯誤碼才會登記，比對規格的測試看得到。
var (
	errBadRequest       = apperr.New("BAD_REQUEST", http.StatusBadRequest, "請求格式不正確")
	errInternal         = apperr.New("INTERNAL", http.StatusInternalServerError, "伺服器發生錯誤")
	errPayloadTooLarge  = apperr.New("PAYLOAD_TOO_LARGE", http.StatusRequestEntityTooLarge, "請求內容太大")
	errInvalidSignature = apperr.New("INVALID_SIGNATURE", http.StatusUnauthorized, "簽章不正確")
)

func newProblem(e *apperr.Error) gen.Problem {
	return gen.Problem{Type: "about:blank", Title: e.Title, Status: e.Status, Code: gen.ProblemCode(e.Code)}
}

// writeProblem 寫出 RFC 9457 Problem。
func writeProblem(w http.ResponseWriter, e *apperr.Error) {
	writeProblemBody(w, e.Status, newProblem(e))
}

func writeProblemBody(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

// extendedProblem 把額外欄位併進 Problem；基本欄位最後寫入，不會被覆蓋。
func extendedProblem(e *apperr.Error) map[string]any {
	p := newProblem(e)
	body := maps.Clone(e.Extensions)
	body["type"], body["title"], body["status"], body["code"] = p.Type, p.Title, p.Status, p.Code
	return body
}

// requestErrorHandler 處理請求無法解析的情況（例如 JSON 格式錯誤）。
func requestErrorHandler(w http.ResponseWriter, r *http.Request, err error) {
	slog.InfoContext(r.Context(), "bad request", "path", r.URL.Path, "err", err)
	writeProblem(w, errBadRequest)
}

// responseErrorHandler 把領域錯誤轉成 Problem；其他錯誤一律 500，完整錯誤只寫進 log。
func responseErrorHandler(w http.ResponseWriter, r *http.Request, err error) {
	var appErr *apperr.Error
	if errors.As(err, &appErr) {
		if len(appErr.Extensions) > 0 {
			writeProblemBody(w, appErr.Status, extendedProblem(appErr))
			return
		}
		writeProblem(w, appErr)
		return
	}
	slog.ErrorContext(r.Context(), "internal error", "path", r.URL.Path, "err", err)
	writeInternalError(w)
}

// writeInternalError 是所有非預期錯誤的回應，不透露內容。
func writeInternalError(w http.ResponseWriter) {
	writeProblem(w, errInternal)
}
