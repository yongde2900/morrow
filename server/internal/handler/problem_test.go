package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"

	"github.com/yongde2900/morrow/server/internal/apperr"
)

// problemBody 回傳 responseErrorHandler 寫出的 status 和 JSON。
func problemBody(t *testing.T, err error) (int, map[string]any) {
	t.Helper()
	rec := httptest.NewRecorder()
	responseErrorHandler(rec, httptest.NewRequest(http.MethodGet, "/", nil), err)
	if got := rec.Header().Get("Content-Type"); got != "application/problem+json" {
		t.Fatalf("Content-Type = %q, want application/problem+json", got)
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	return rec.Code, body
}

func TestProblemCarriesExtensions(t *testing.T) {
	scheduled := time.Date(2026, 12, 25, 8, 30, 0, 123456000, time.UTC)
	err := apperr.New("PENDING", http.StatusForbidden, "刪除中").WithExtensions(map[string]any{"deletionScheduledAt": scheduled})

	status, body := problemBody(t, err)

	want := map[string]any{
		"type": "about:blank", "title": "刪除中", "status": float64(403), "code": "PENDING",
		"deletionScheduledAt": "2026-12-25T08:30:00.123456Z",
	}
	if status != http.StatusForbidden || !reflect.DeepEqual(body, want) {
		t.Fatalf("got %d %v, want 403 %v", status, body, want)
	}
}

func TestProblemExtensionsCannotOverrideBaseFields(t *testing.T) {
	err := apperr.New("PENDING", http.StatusForbidden, "刪除中").WithExtensions(map[string]any{
		"type": "x", "title": "x", "status": 200, "code": "x",
	})

	status, body := problemBody(t, err)

	want := map[string]any{"type": "about:blank", "title": "刪除中", "status": float64(403), "code": "PENDING"}
	if status != http.StatusForbidden || !reflect.DeepEqual(body, want) {
		t.Fatalf("got %d %v, want 403 %v", status, body, want)
	}
}

func TestProblemWithoutExtensionsHasOnlyBaseFields(t *testing.T) {
	for _, err := range []error{apperr.New("X", http.StatusConflict, "標題"), errors.New("boom")} {
		_, body := problemBody(t, err)
		if len(body) != 4 {
			t.Fatalf("body for %v = %v, want only type, title, status, code", err, body)
		}
	}
}
