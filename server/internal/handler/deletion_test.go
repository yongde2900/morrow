package handler_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/yongde2900/morrow/server/internal/domain/designer"
)

const amyCredentials = `{"email":"amy@example.com","password":"correct-horse"}`

// registerAmy 註冊一個帳號，回傳它的 Authorization header 和 user id。
func registerAmy(t *testing.T, srv *httptest.Server) (string, uuid.UUID) {
	t.Helper()
	reg := call(t, srv, http.MethodPost, "/v1/auth/register", "", amyCredentials)
	if reg.status != http.StatusCreated {
		t.Fatalf("register: %d %v", reg.status, reg.body)
	}
	token, _ := reg.body["token"].(string)
	user, _ := reg.body["user"].(map[string]any)
	id, _ := user["id"].(string)
	return "Bearer " + token, uuid.MustParse(id)
}

// wantUTCTime 解析回應裡的時間欄位，並確認是 UTC。
func wantUTCTime(t *testing.T, got response, field string) time.Time {
	t.Helper()
	s, _ := got.body[field].(string)
	parsed, err := time.Parse(time.RFC3339Nano, s)
	if err != nil || !strings.HasSuffix(s, "Z") {
		t.Fatalf("%s = %q, want RFC 3339 UTC; response %d %v", field, s, got.status, got.body)
	}
	return parsed
}

func TestRequestAccountDeletionErrors(t *testing.T) {
	srv, _ := newServer(t)
	authorization, _ := registerAmy(t, srv)

	wantProblem(t, call(t, srv, http.MethodPost, "/v1/me/deletion", "", `{"password":"correct-horse"}`), http.StatusUnauthorized, "UNAUTHENTICATED")
	wantProblem(t, call(t, srv, http.MethodPost, "/v1/me/deletion", authorization, `{}`), http.StatusBadRequest, "BAD_REQUEST")
	wantProblem(t, call(t, srv, http.MethodPost, "/v1/me/deletion", authorization, `{"password":"wrong-horse"}`), http.StatusUnprocessableEntity, "INVALID_PASSWORD")
	if me := call(t, srv, http.MethodGet, "/v1/me", authorization, ""); me.status != http.StatusOK {
		t.Fatalf("me after failed requests: %d %v", me.status, me.body)
	}
}

func TestRequestAccountDeletionAttemptLimit(t *testing.T) {
	srv, _ := newServer(t)
	authorization, _ := registerAmy(t, srv)

	for range 5 {
		wantProblem(t, call(t, srv, http.MethodPost, "/v1/me/deletion", authorization, `{"password":"wrong-horse"}`), http.StatusUnprocessableEntity, "INVALID_PASSWORD")
	}
	wantProblem(t, call(t, srv, http.MethodPost, "/v1/me/deletion", authorization, `{"password":"wrong-horse"}`), http.StatusTooManyRequests, "TOO_MANY_ATTEMPTS")
}

func TestAccountDeletionAndCancelFlow(t *testing.T) {
	srv, designerSvc := newServer(t)
	ctx := context.Background()
	authorization, userID := registerAmy(t, srv)
	application, err := designerSvc.Apply(ctx, userID, designer.ApplicationInput{
		DisplayName: "Amy", ShopName: "Amy Hair", Instagram: "amy.hair", Skills: designer.AllSkills[:1],
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := designerSvc.Approve(ctx, application.ID); err != nil {
		t.Fatal(err)
	}

	deletion := call(t, srv, http.MethodPost, "/v1/me/deletion", authorization, `{"password":"correct-horse"}`)
	if deletion.status != http.StatusOK {
		t.Fatalf("request deletion: %d %v", deletion.status, deletion.body)
	}
	scheduled := wantUTCTime(t, deletion, "scheduledAt")
	if diff := time.Until(scheduled) - 14*24*time.Hour; diff.Abs() > 5*time.Second {
		t.Fatalf("scheduledAt = %v, want 14 days from now", scheduled)
	}
	wantProblem(t, call(t, srv, http.MethodGet, "/v1/me", authorization, ""), http.StatusUnauthorized, "UNAUTHENTICATED")

	login := call(t, srv, http.MethodPost, "/v1/auth/login", "", amyCredentials)
	wantProblem(t, login, http.StatusForbidden, "ACCOUNT_PENDING_DELETION")
	if got := wantUTCTime(t, login, "deletionScheduledAt"); !got.Equal(scheduled) {
		t.Fatalf("deletionScheduledAt = %v, want %v", got, scheduled)
	}
	cancelToken, _ := login.body["deletionCancelToken"].(string)
	if cancelToken == "" || login.body["token"] != nil {
		t.Fatalf("login body = %v, want a cancel token and no session token", login.body)
	}

	cancelBody := `{"cancelToken":"` + cancelToken + `"}`
	cancelled := call(t, srv, http.MethodPost, "/v1/auth/deletion/cancel", "", cancelBody)
	if cancelled.status != http.StatusOK {
		t.Fatalf("cancel: %d %v", cancelled.status, cancelled.body)
	}
	user, _ := cancelled.body["user"].(map[string]any)
	if user["id"] != userID.String() || user["isDesigner"] != true {
		t.Fatalf("cancel user = %v, want designer %s", user, userID)
	}
	token, _ := cancelled.body["token"].(string)
	if me := call(t, srv, http.MethodGet, "/v1/me", "Bearer "+token, ""); me.status != http.StatusOK {
		t.Fatalf("me after cancel: %d %v", me.status, me.body)
	}

	wantProblem(t, call(t, srv, http.MethodPost, "/v1/auth/deletion/cancel", "", cancelBody), http.StatusUnauthorized, "INVALID_CANCEL_TOKEN")
}
