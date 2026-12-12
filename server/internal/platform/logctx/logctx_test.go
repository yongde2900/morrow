package logctx_test

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5/middleware"

	"github.com/yongde2900/morrow/server/internal/platform/logctx"
)

// requestContext 回傳經過 middleware.RequestID 的 context 和它的 request id。
func requestContext(t *testing.T) (ctx context.Context, id string) {
	t.Helper()
	middleware.RequestID(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		ctx, id = r.Context(), middleware.GetReqID(r.Context())
	})).ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
	if id == "" {
		t.Fatal("no request id")
	}
	return ctx, id
}

func TestHandlerAddsRequestID(t *testing.T) {
	ctx, id := requestContext(t)

	for name, derive := range map[string]func(*slog.Logger) *slog.Logger{
		"plain":     func(l *slog.Logger) *slog.Logger { return l },
		"With":      func(l *slog.Logger) *slog.Logger { return l.With("k", "v") },
		"WithGroup": func(l *slog.Logger) *slog.Logger { return l.WithGroup("g") },
	} {
		t.Run(name, func(t *testing.T) {
			var buf bytes.Buffer
			logger := derive(slog.New(logctx.NewHandler(slog.NewTextHandler(&buf, nil))))

			logger.InfoContext(ctx, "hello")

			// WithGroup 之後的屬性名稱會帶群組前綴（g.request_id）。
			if !strings.Contains(buf.String(), "request_id="+id) {
				t.Errorf("log = %q, want request_id=%s", buf.String(), id)
			}
		})
	}
}

func TestHandlerOmitsMissingRequestID(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(logctx.NewHandler(slog.NewTextHandler(&buf, nil)))

	logger.InfoContext(context.Background(), "hello")

	if strings.Contains(buf.String(), "request_id") {
		t.Errorf("log = %q, want no request_id", buf.String())
	}
}
