package handler_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/yongde2900/morrow/server/internal/auth"
	"github.com/yongde2900/morrow/server/internal/handler"
	"github.com/yongde2900/morrow/server/internal/platform/db/dbtest"
	"github.com/yongde2900/morrow/server/internal/platform/redis/redistest"
)

func newServer(t *testing.T) *httptest.Server {
	t.Helper()
	router, err := handler.NewRouter(
		handler.Config{MinSupportedAppVersion: "1.0.0", LatestAppVersion: "1.2.0"},
		auth.NewService(dbtest.New(t), redistest.New(t)),
	)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(router)
	t.Cleanup(srv.Close)
	return srv
}

type response struct {
	status      int
	contentType string
	body        map[string]any
}

func call(t *testing.T, srv *httptest.Server, method, path, authorization, body string) response {
	t.Helper()
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	req, err := http.NewRequest(method, srv.URL+path, reader)
	if err != nil {
		t.Fatal(err)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if authorization != "" {
		req.Header.Set("Authorization", authorization)
	}
	res, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	out := response{status: res.StatusCode, contentType: res.Header.Get("Content-Type")}
	if len(bytes.TrimSpace(raw)) > 0 {
		if err := json.Unmarshal(raw, &out.body); err != nil {
			t.Fatalf("%s %s: invalid JSON %q: %v", method, path, raw, err)
		}
	}
	return out
}

func wantProblem(t *testing.T, got response, status int, code string) {
	t.Helper()
	if got.status != status || got.body["code"] != code {
		t.Fatalf("got %d %v, want %d code %s", got.status, got.body, status, code)
	}
	if got.contentType != "application/problem+json" {
		t.Fatalf("Content-Type = %q, want application/problem+json", got.contentType)
	}
}

func TestGetAppConfigNeedsNoToken(t *testing.T) {
	srv := newServer(t)
	got := call(t, srv, http.MethodGet, "/v1/app/config", "", "")
	if got.status != http.StatusOK || got.body["minSupportedVersion"] != "1.0.0" || got.body["latestVersion"] != "1.2.0" {
		t.Fatalf("got %d %v", got.status, got.body)
	}
}

func TestRegisterMeLogoutFlow(t *testing.T) {
	srv := newServer(t)

	reg := call(t, srv, http.MethodPost, "/v1/auth/register", "", `{"email":"Amy@Example.com","password":"correct-horse"}`)
	if reg.status != http.StatusCreated {
		t.Fatalf("register: %d %v", reg.status, reg.body)
	}
	token, _ := reg.body["token"].(string)
	user, _ := reg.body["user"].(map[string]any)
	if token == "" || user["email"] != "amy@example.com" || user["id"] == "" || user["createdAt"] == "" {
		t.Fatalf("register body = %v", reg.body)
	}

	me := call(t, srv, http.MethodGet, "/v1/me", "Bearer "+token, "")
	if me.status != http.StatusOK || me.body["id"] != user["id"] {
		t.Fatalf("me: %d %v", me.status, me.body)
	}

	out := call(t, srv, http.MethodPost, "/v1/auth/logout", "Bearer "+token, "")
	if out.status != http.StatusNoContent {
		t.Fatalf("logout: %d %v", out.status, out.body)
	}

	wantProblem(t, call(t, srv, http.MethodGet, "/v1/me", "Bearer "+token, ""), http.StatusUnauthorized, "UNAUTHENTICATED")
}

func TestLoginThenMe(t *testing.T) {
	srv := newServer(t)
	call(t, srv, http.MethodPost, "/v1/auth/register", "", `{"email":"amy@example.com","password":"correct-horse"}`)

	login := call(t, srv, http.MethodPost, "/v1/auth/login", "", `{"email":"amy@example.com","password":"correct-horse"}`)
	if login.status != http.StatusOK {
		t.Fatalf("login: %d %v", login.status, login.body)
	}
	token, _ := login.body["token"].(string)
	if me := call(t, srv, http.MethodGet, "/v1/me", "bearer "+token, ""); me.status != http.StatusOK {
		t.Fatalf("me with lowercase scheme: %d %v", me.status, me.body)
	}
}

func TestProtectedEndpointsRejectMissingOrBadTokens(t *testing.T) {
	srv := newServer(t)
	for _, authorization := range []string{"", "Basic abc", "Bearer", "Bearer not-a-token"} {
		wantProblem(t, call(t, srv, http.MethodGet, "/v1/me", authorization, ""), http.StatusUnauthorized, "UNAUTHENTICATED")
		wantProblem(t, call(t, srv, http.MethodPost, "/v1/auth/logout", authorization, ""), http.StatusUnauthorized, "UNAUTHENTICATED")
	}
}

func TestAuthErrorsAreProblems(t *testing.T) {
	srv := newServer(t)
	call(t, srv, http.MethodPost, "/v1/auth/register", "", `{"email":"amy@example.com","password":"correct-horse"}`)

	wantProblem(t, call(t, srv, http.MethodPost, "/v1/auth/register", "", `{"email":"amy@example.com","password":"correct-horse"}`), http.StatusConflict, "EMAIL_TAKEN")
	wantProblem(t, call(t, srv, http.MethodPost, "/v1/auth/register", "", `{"email":"not-an-email","password":"correct-horse"}`), http.StatusUnprocessableEntity, "INVALID_EMAIL")
	wantProblem(t, call(t, srv, http.MethodPost, "/v1/auth/register", "", `{"email":"bob@example.com","password":"short"}`), http.StatusUnprocessableEntity, "WEAK_PASSWORD")
	wantProblem(t, call(t, srv, http.MethodPost, "/v1/auth/login", "", `{"email":"amy@example.com","password":"wrong-horse"}`), http.StatusUnauthorized, "INVALID_CREDENTIALS")
	wantProblem(t, call(t, srv, http.MethodPost, "/v1/auth/login", "", `{"email":`), http.StatusBadRequest, "BAD_REQUEST")
}
