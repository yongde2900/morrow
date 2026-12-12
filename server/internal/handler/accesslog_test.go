package handler

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5/middleware"

	"github.com/yongde2900/morrow/server/internal/domain/auth"
	"github.com/yongde2900/morrow/server/internal/domain/designer"
	"github.com/yongde2900/morrow/server/internal/flow/account"
	"github.com/yongde2900/morrow/server/internal/platform/db/dbtest"
	"github.com/yongde2900/morrow/server/internal/platform/logtest"
	"github.com/yongde2900/morrow/server/internal/platform/redis/redistest"
)

// accessLine 回傳 log 裡唯一的一筆 access log。
func accessLine(t *testing.T, logged string) string {
	t.Helper()
	var lines []string
	for line := range strings.Lines(logged) {
		if strings.Contains(line, " msg=request ") {
			lines = append(lines, line)
		}
	}
	if len(lines) != 1 {
		t.Fatalf("got %d access log lines, want 1: %q", len(lines), logged)
	}
	return lines[0]
}

func wantFields(t *testing.T, line string, fields ...string) {
	t.Helper()
	for _, field := range fields {
		if !strings.Contains(line, " "+field) {
			t.Errorf("access log = %q, want %q", line, field)
		}
	}
}

func TestAccessLogRecordsRequest(t *testing.T) {
	logged := logtest.Capture(t)
	h := middleware.RequestID(accessLog(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusCreated)
		_, _ = io.WriteString(w, "ok")
	})))

	req := httptest.NewRequest(http.MethodPost, "/v1/x?token=secret", strings.NewReader(`{"password":"secret"}`))
	req.Header.Set("Authorization", "Bearer secret")

	h.ServeHTTP(httptest.NewRecorder(), req)

	line := accessLine(t, logged.String())
	wantFields(t, line, "method=POST ", "path=/v1/x ", "status=201 ", "bytes=2 ", "duration=", "request_id=")
	if strings.Contains(line, `request_id=""`) {
		t.Errorf("access log = %q, want a non-empty request_id", line)
	}
	if strings.Contains(logged.String(), "secret") {
		t.Errorf("log contains a secret from the query, header or body: %q", logged)
	}
}

func TestAccessLogDefaultsToStatusOK(t *testing.T) {
	logged := logtest.Capture(t)
	h := accessLog(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))

	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/v1/x", nil))

	wantFields(t, accessLine(t, logged.String()), "status=200 ", "bytes=0 ")
}

func TestAccessLogRecordsPanicAsInternalError(t *testing.T) {
	logged := logtest.Capture(t)
	h := middleware.RequestID(accessLog(middleware.Recoverer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic("boom")
	}))))

	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/v1/x", nil))

	wantFields(t, accessLine(t, logged.String()), "status=500 ")
}

// Recoverer 會把 http.ErrAbortHandler 重新丟出，中斷的請求也要記到。
func TestAccessLogRecordsAbortedRequest(t *testing.T) {
	logged := logtest.Capture(t)
	h := middleware.RequestID(accessLog(middleware.Recoverer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic(http.ErrAbortHandler)
	}))))

	func() {
		defer func() {
			if got := recover(); got != http.ErrAbortHandler {
				t.Errorf("recover() = %v, want http.ErrAbortHandler", got)
			}
		}()
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/v1/x", nil))
	}()

	wantFields(t, accessLine(t, logged.String()), "status=500 ")
}

// 被請求驗證擋下的請求也要記到。
func TestRouterLogsRejectedRequests(t *testing.T) {
	d := dbtest.New(t)
	authSvc, designerSvc := auth.NewService(d, redistest.New(t)), designer.NewService(d)
	router, err := NewRouter(Config{}, authSvc, designerSvc, account.NewService(authSvc, designerSvc, 0))
	if err != nil {
		t.Fatal(err)
	}
	logged := logtest.Capture(t)
	req := httptest.NewRequest(http.MethodPost, "/v1/auth/login", strings.NewReader(`{"email":`))
	req.Header.Set("Content-Type", "application/json")

	router.ServeHTTP(httptest.NewRecorder(), req)

	wantFields(t, accessLine(t, logged.String()), "path=/v1/auth/login ", "status=400 ")
}
