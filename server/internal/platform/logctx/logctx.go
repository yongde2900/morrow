// Package logctx 把 context 裡的請求資訊加到 log 上。
package logctx

import (
	"context"
	"io"
	"log/slog"

	"github.com/go-chi/chi/v5/middleware"
)

type handler struct{ next slog.Handler }

// NewHandler 包住 next：context 有 request id 時，紀錄加上 request_id。
// WithGroup 之後的紀錄，request_id 會和其他屬性一樣帶群組前綴。
func NewHandler(next slog.Handler) slog.Handler {
	return handler{next: next}
}

// New 回傳正式執行用的 logger：每筆紀錄一行 JSON 寫到 w，並加上 request_id。
func New(w io.Writer) *slog.Logger {
	return slog.New(NewHandler(slog.NewJSONHandler(w, nil)))
}

func (h handler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.next.Enabled(ctx, level)
}

func (h handler) Handle(ctx context.Context, r slog.Record) error {
	if id := middleware.GetReqID(ctx); id != "" {
		r = r.Clone()
		r.AddAttrs(slog.String("request_id", id))
	}
	return h.next.Handle(ctx, r)
}

func (h handler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return handler{next: h.next.WithAttrs(attrs)}
}

func (h handler) WithGroup(name string) slog.Handler {
	return handler{next: h.next.WithGroup(name)}
}
