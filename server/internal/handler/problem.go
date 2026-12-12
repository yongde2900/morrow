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

func newProblem(status int, code, title string) gen.Problem {
	return gen.Problem{Type: "about:blank", Title: title, Status: status, Code: code}
}

// writeProblem 寫出 RFC 9457 Problem。
func writeProblem(w http.ResponseWriter, status int, code, title string) {
	writeProblemBody(w, status, newProblem(status, code, title))
}

func writeProblemBody(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

// extendedProblem 把額外欄位併進 Problem；基本欄位最後寫入，不會被覆蓋。
func extendedProblem(e *apperr.Error) map[string]any {
	p := newProblem(e.Status, e.Code, e.Title)
	body := maps.Clone(e.Extensions)
	body["type"], body["title"], body["status"], body["code"] = p.Type, p.Title, p.Status, p.Code
	return body
}

// requestErrorHandler 處理請求無法解析的情況（例如 JSON 格式錯誤）。
func requestErrorHandler(w http.ResponseWriter, r *http.Request, err error) {
	slog.InfoContext(r.Context(), "bad request", "path", r.URL.Path, "err", err)
	writeProblem(w, http.StatusBadRequest, "BAD_REQUEST", "請求格式不正確")
}

// responseErrorHandler 把領域錯誤轉成 Problem；其他錯誤一律 500，完整錯誤只寫進 log。
func responseErrorHandler(w http.ResponseWriter, r *http.Request, err error) {
	var appErr *apperr.Error
	if errors.As(err, &appErr) {
		if len(appErr.Extensions) > 0 {
			writeProblemBody(w, appErr.Status, extendedProblem(appErr))
			return
		}
		writeProblem(w, appErr.Status, appErr.Code, appErr.Title)
		return
	}
	slog.ErrorContext(r.Context(), "internal error", "path", r.URL.Path, "err", err)
	writeInternalError(w)
}

// writeInternalError 是所有非預期錯誤的回應，不透露內容。
func writeInternalError(w http.ResponseWriter) {
	writeProblem(w, http.StatusInternalServerError, "INTERNAL", "伺服器發生錯誤")
}
