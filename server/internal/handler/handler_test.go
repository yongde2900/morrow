package handler_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/yongde2900/morrow/server/internal/api/gen"
	"github.com/yongde2900/morrow/server/internal/handler"
)

func TestGetAppConfig(t *testing.T) {
	h := handler.New(handler.Config{MinSupportedAppVersion: "1.0.0", LatestAppVersion: "1.2.0"})
	srv := gen.HandlerFromMux(gen.NewStrictHandler(h, nil), chi.NewRouter())

	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/app/config", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	var got gen.AppConfig
	if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}
	if got.MinSupportedVersion != "1.0.0" || got.LatestVersion != "1.2.0" {
		t.Fatalf("got %+v", got)
	}
}
