package handler

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/yongde2900/morrow/server/internal/api/gen"
)

const testMax = 1 << 20

// serveLimited 讓請求經過 limitBody，下一層回 200 並記下它讀到的本文。
func serveLimited(req *http.Request) (rec *httptest.ResponseRecorder, called bool, got []byte) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		got, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusOK)
	})
	rec = httptest.NewRecorder()
	limitBody(testMax, "/dev/video/uploads/")(next).ServeHTTP(rec, req)
	return rec, called, got
}

func wantPayloadTooLarge(t *testing.T, rec *httptest.ResponseRecorder, called bool) {
	t.Helper()
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("status = %d, want 413", rec.Code)
	}
	if got := rec.Header().Get("Content-Type"); got != "application/problem+json" {
		t.Errorf("Content-Type = %q, want application/problem+json", got)
	}
	var problem gen.Problem
	if err := json.Unmarshal(rec.Body.Bytes(), &problem); err != nil {
		t.Fatalf("body = %q: %v", rec.Body, err)
	}
	if problem.Code != "PAYLOAD_TOO_LARGE" {
		t.Errorf("code = %q, want PAYLOAD_TOO_LARGE", problem.Code)
	}
	if called {
		t.Error("next handler was called")
	}
}

func TestLimitBodyRejectsByContentLength(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/v1/x", bytes.NewReader(make([]byte, testMax+1)))
	if req.ContentLength != testMax+1 {
		t.Fatalf("ContentLength = %d", req.ContentLength)
	}

	rec, called, _ := serveLimited(req)

	wantPayloadTooLarge(t, rec, called)
}

func TestLimitBodyRejectsChunkedBody(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/v1/x", io.MultiReader(bytes.NewReader(make([]byte, testMax+1))))
	req.ContentLength = -1

	rec, called, _ := serveLimited(req)

	wantPayloadTooLarge(t, rec, called)
}

func TestLimitBodyAllowsExactlyMax(t *testing.T) {
	for _, chunked := range []bool{false, true} {
		body := bytes.Repeat([]byte("a"), testMax)
		var src io.Reader = bytes.NewReader(body)
		if chunked {
			src = io.MultiReader(src)
		}
		req := httptest.NewRequest(http.MethodPost, "/v1/x", src)
		if chunked {
			req.ContentLength = -1
		}

		rec, called, got := serveLimited(req)

		if rec.Code != http.StatusOK || !called {
			t.Errorf("chunked=%v: status = %d, called = %v, want 200 and called", chunked, rec.Code, called)
		}
		if !bytes.Equal(got, body) {
			t.Errorf("chunked=%v: next read %d bytes, want %d", chunked, len(got), len(body))
		}
	}
}

func TestLimitBodySkipsPrefix(t *testing.T) {
	body := strings.Repeat("a", 2*testMax)
	req := httptest.NewRequest(http.MethodPut, "/dev/video/uploads/abc", strings.NewReader(body))

	rec, called, got := serveLimited(req)

	if rec.Code != http.StatusOK || !called {
		t.Errorf("status = %d, called = %v, want 200 and called", rec.Code, called)
	}
	if len(got) != len(body) {
		t.Errorf("next read %d bytes, want %d", len(got), len(body))
	}
}
