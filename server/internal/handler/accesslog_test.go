package handler

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5/middleware"

	"github.com/yongde2900/morrow/server/internal/domain/auth"
	"github.com/yongde2900/morrow/server/internal/domain/designer"
	"github.com/yongde2900/morrow/server/internal/domain/work"
	"github.com/yongde2900/morrow/server/internal/flow/account"
	"github.com/yongde2900/morrow/server/internal/platform/db/dbtest"
	"github.com/yongde2900/morrow/server/internal/platform/logtest"
	"github.com/yongde2900/morrow/server/internal/platform/redis/redistest"
)

// logLine 回傳 log 裡唯一一筆 msg 相符的紀錄；msg 要照 TextHandler 寫出的樣子（有空白時含引號）。
func logLine(t *testing.T, logged, msg string) string {
	t.Helper()
	var lines []string
	for line := range strings.Lines(logged) {
		if strings.Contains(line, " msg="+msg+" ") {
			lines = append(lines, strings.TrimSuffix(line, "\n")+" ")
		}
	}
	if len(lines) != 1 {
		t.Fatalf("got %d %s log lines, want 1: %q", len(lines), msg, logged)
	}
	return lines[0]
}

// accessLine 回傳 log 裡唯一的一筆 access log。
func accessLine(t *testing.T, logged string) string {
	t.Helper()
	return logLine(t, logged, "request")
}

// requestID 取出紀錄裡的 request_id；沒有、空白或重複都算失敗。
func requestID(t *testing.T, line string) string {
	t.Helper()
	_, rest, ok := strings.Cut(line, " request_id=")
	id, _, _ := strings.Cut(rest, " ")
	if !ok || id == "" || id == `""` || strings.Contains(rest, "request_id=") {
		t.Fatalf("log = %q, want exactly one non-empty request_id", line)
	}
	return id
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
	wantFields(t, line, "method=POST ", "path=/v1/x ", "status=201 ", "bytes=2 ", "duration_ms=")
	if strings.Contains(line, " duration=") {
		t.Errorf("access log = %q, want no duration field", line)
	}
	requestID(t, line)
	if strings.Contains(logged.String(), "secret") {
		t.Errorf("log contains a secret from the query, header or body: %q", logged)
	}
}

func TestAccessLogRecordsDurationInMilliseconds(t *testing.T) {
	logged := logtest.Capture(t)
	h := accessLog(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		time.Sleep(5 * time.Millisecond)
	}))

	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/v1/x", nil))

	line := accessLine(t, logged.String())
	_, rest, _ := strings.Cut(line, " duration_ms=")
	value, _, _ := strings.Cut(rest, " ")
	ms, err := strconv.ParseFloat(value, 64)
	if err != nil || ms < 5 || ms >= 1000 {
		t.Errorf("access log = %q, want duration_ms in [5, 1000)", line)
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
	h := middleware.RequestID(accessLog(recoverPanic(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic("boom")
	}))))

	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/v1/x", nil))

	wantFields(t, accessLine(t, logged.String()), "status=500 ")
}

// recoverPanic 會把 http.ErrAbortHandler 重新丟出，中斷的請求也要記到。
func TestAccessLogRecordsAbortedRequest(t *testing.T) {
	logged := logtest.Capture(t)
	h := middleware.RequestID(accessLog(recoverPanic(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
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
	authSvc := auth.NewService(d, redistest.New(t))
	designerSvc := designer.NewService(d, authSvc)
	// 這個測試的請求都不會走到 work，不需要影片服務和 River。
	workSvc := work.NewService(d, designerSvc, nil, nil)
	router, err := NewRouter(Config{}, Deps{Auth: authSvc, Designer: designerSvc, Account: account.NewService(authSvc, designerSvc, workSvc, 0)})
	if err != nil {
		t.Fatal(err)
	}
	logged := logtest.Capture(t)
	req := httptest.NewRequest(http.MethodPost, "/v1/auth/login", strings.NewReader(`{"email":`))
	req.Header.Set("Content-Type", "application/json")

	router.ServeHTTP(httptest.NewRecorder(), req)

	line := accessLine(t, logged.String())
	wantFields(t, line, "path=/v1/auth/login ", "status=400 ")
	if got, want := requestID(t, logLine(t, logged.String(), `"bad request"`)), requestID(t, line); got != want {
		t.Errorf("bad request request_id = %q, want %q", got, want)
	}
}
