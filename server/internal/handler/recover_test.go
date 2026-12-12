package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5/middleware"

	"github.com/yongde2900/morrow/server/internal/api/gen"
	"github.com/yongde2900/morrow/server/internal/platform/logtest"
)

// servePanic 讓請求經過和 router 相同順序的 log middleware，handler 以 value panic。
func servePanic(w http.ResponseWriter, value any) {
	h := middleware.RequestID(accessLog(recoverPanic(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic(value)
	}))))
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/v1/x", nil))
}

func TestRecoverPanicRespondsInternalErrorAndLogs(t *testing.T) {
	logged := logtest.Capture(t)
	rec := httptest.NewRecorder()

	servePanic(rec, "boom")

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want 500", rec.Code)
	}
	if got := rec.Header().Get("Content-Type"); got != "application/problem+json" {
		t.Errorf("Content-Type = %q, want application/problem+json", got)
	}
	var problem gen.Problem
	if err := json.Unmarshal(rec.Body.Bytes(), &problem); err != nil {
		t.Fatalf("body = %q: %v", rec.Body, err)
	}
	if problem.Code != "INTERNAL" {
		t.Errorf("code = %q, want INTERNAL", problem.Code)
	}

	line := logLine(t, logged.String(), "panic")
	wantFields(t, line, "level=ERROR ", "panic=boom ", "stack=", "request_id=")
	wantFields(t, accessLine(t, logged.String()), "status=500 ", "request_id="+requestID(t, line))
}

func TestRecoverPanicRethrowsAbortHandler(t *testing.T) {
	logged := logtest.Capture(t)

	func() {
		defer func() {
			if got := recover(); got != http.ErrAbortHandler {
				t.Errorf("recover() = %v, want http.ErrAbortHandler", got)
			}
		}()
		servePanic(httptest.NewRecorder(), http.ErrAbortHandler)
	}()

	if strings.Contains(logged.String(), "msg=panic ") {
		t.Errorf("log = %q, want no panic record", logged)
	}
}
