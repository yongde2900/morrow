package handler_test

import (
	"bytes"
	"io"
	"log"
	"log/slog"
	"net/http"
	"strings"
	"testing"
)

func TestRequestValidationRejectsSpecViolations(t *testing.T) {
	srv, _ := newServer(t)
	authorization, _ := registerUser(t, srv)

	for name, tc := range map[string]struct{ path, body string }{
		"skill not in enum":    {"/v1/designer-applications", `{"displayName":"Amy","shopName":"Mori Hair","instagram":"amy","skills":["cut"]}`},
		"missing instagram":    {"/v1/designer-applications", `{"displayName":"Amy","shopName":"Mori Hair","skills":["hair"]}`},
		"displayName a number": {"/v1/designer-applications", `{"displayName":123,"shopName":"Mori Hair","instagram":"amy","skills":["hair"]}`},
		"skills a string":      {"/v1/designer-applications", `{"displayName":"Amy","shopName":"Mori Hair","instagram":"amy","skills":"hair"}`},
		"register no password": {"/v1/auth/register", `{"email":"bob@example.com"}`},
		"incomplete JSON":      {"/v1/auth/login", `{"email":`},
	} {
		t.Run(name, func(t *testing.T) {
			got := call(t, srv, http.MethodPost, tc.path, authorization, tc.body)
			wantProblem(t, got, http.StatusBadRequest, "BAD_REQUEST")
		})
	}

	t.Run("wrong Content-Type", func(t *testing.T) {
		req, err := http.NewRequest(http.MethodPost, srv.URL+"/v1/designer-applications", strings.NewReader(validApplication))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "text/plain")
		req.Header.Set("Authorization", authorization)
		res, err := srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		raw, _ := io.ReadAll(res.Body)
		if res.StatusCode != http.StatusBadRequest || res.Header.Get("Content-Type") != "application/problem+json" ||
			!strings.Contains(string(raw), `"code":"BAD_REQUEST"`) {
			t.Fatalf("got %d %q %s, want 400 BAD_REQUEST problem", res.StatusCode, res.Header.Get("Content-Type"), raw)
		}
	})
}

func TestRequestValidationLeavesDomainRulesToService(t *testing.T) {
	srv, _ := newServer(t)
	authorization, _ := registerUser(t, srv)

	for body, code := range map[string]string{
		`{"displayName":"","shopName":"Mori Hair","instagram":"amy","skills":["hair"]}`:                                         "INVALID_DISPLAY_NAME",
		`{"displayName":"Amy","shopName":"Mori Hair","instagram":"amy","skills":[]}`:                                            "INVALID_SKILLS",
		`{"displayName":"Amy","shopName":"Mori Hair","instagram":"amy","skills":["hair","hair","nail","lash","brow","makeup"]}`: "INVALID_SKILLS",
	} {
		got := call(t, srv, http.MethodPost, "/v1/designer-applications", authorization, body)
		wantProblem(t, got, http.StatusUnprocessableEntity, code)
	}

	extra := `{"displayName":"Amy","shopName":"Mori Hair","instagram":"amy","skills":["hair"],"note":"x"}`
	if got := call(t, srv, http.MethodPost, "/v1/designer-applications", authorization, extra); got.status != http.StatusCreated {
		t.Fatalf("unknown field: %d %v, want 201", got.status, got.body)
	}
}

func TestRequestValidationKeepsAuthAndRouting(t *testing.T) {
	srv, _ := newServer(t)
	authorization, _ := registerUser(t, srv)

	wantProblem(t, call(t, srv, http.MethodPost, "/v1/designer-applications", "", validApplication), http.StatusUnauthorized, "UNAUTHENTICATED")
	// 設計文件 §2.4：先檢查規格，才檢查認證。
	invalid := `{"displayName":"Amy","shopName":"Mori Hair","instagram":"amy","skills":["cut"]}`
	wantProblem(t, call(t, srv, http.MethodPost, "/v1/designer-applications", "", invalid), http.StatusBadRequest, "BAD_REQUEST")

	// chi 的 404／405 不是 JSON，所以不用 call()。
	for _, tc := range []struct {
		method, path string
		status       int
	}{
		{http.MethodGet, "/v1/does-not-exist", http.StatusNotFound},
		{http.MethodDelete, "/v1/me", http.StatusMethodNotAllowed},
	} {
		req, err := http.NewRequest(tc.method, srv.URL+tc.path, nil)
		if err != nil {
			t.Fatal(err)
		}
		res, err := srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != tc.status {
			t.Errorf("%s %s = %d, want %d", tc.method, tc.path, res.StatusCode, tc.status)
		}
	}

	for _, path := range []string{"/v1/me", "/v1/me/designer-application"} {
		if got := call(t, srv, http.MethodGet, path, authorization, ""); got.status != http.StatusOK {
			t.Errorf("GET %s = %d %v, want 200", path, got.status, got.body)
		}
	}
}

// captureLog 把 slog 的輸出改寫進回傳的 buffer，測完復原。
func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	// slog.SetDefault 也會接管 log package，只換回 slog 的預設值不會復原它。
	logger, writer, flags := slog.Default(), log.Writer(), log.Flags()
	t.Cleanup(func() {
		slog.SetDefault(logger)
		log.SetOutput(writer)
		log.SetFlags(flags)
	})
	var buf bytes.Buffer
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))
	return &buf
}

// 被擋下的請求只在 log 記路徑和原因，不能帶出送來的值（例如明文密碼）。
func TestRequestValidationDoesNotLogValues(t *testing.T) {
	srv, _ := newServer(t)

	for name, tc := range map[string]struct{ body, secret string }{
		"missing field beside password": {`{"password":"hunter2-secret"}`, "hunter2-secret"},
		"password with wrong type":      {`{"email":"amy@example.com","password":90817263}`, "90817263"},
		"wrong type beside password":    {`{"email":123,"password":"hunter2-secret"}`, "hunter2-secret"},
		"body is not an object":         {`"hunter2-secret"`, "hunter2-secret"},
		"incomplete JSON":               {`{"password":"hunter2-secret"`, "hunter2-secret"},
	} {
		t.Run(name, func(t *testing.T) {
			logged := captureLog(t)
			got := call(t, srv, http.MethodPost, "/v1/auth/login", "", tc.body)
			wantProblem(t, got, http.StatusBadRequest, "BAD_REQUEST")
			if !strings.Contains(logged.String(), "bad request") {
				t.Fatalf("log = %q, want the rejection to be logged", logged)
			}
			if strings.Contains(logged.String(), tc.secret) {
				t.Fatalf("log contains the submitted value %q: %s", tc.secret, logged)
			}
		})
	}
}
