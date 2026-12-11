package handler_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/google/uuid"
)

const validApplication = `{"displayName":"Amy","shopName":"Mori Hair","instagram":"@Amy","skills":["makeup","hair"]}`

// registerUser 註冊一個新帳號，回傳 Authorization header 和回應裡的 user。
func registerUser(t *testing.T, srv *httptest.Server) (string, map[string]any) {
	t.Helper()
	got := call(t, srv, http.MethodPost, "/v1/auth/register", "", `{"email":"amy@example.com","password":"correct-horse"}`)
	if got.status != http.StatusCreated {
		t.Fatalf("register: %d %v", got.status, got.body)
	}
	token, _ := got.body["token"].(string)
	user, _ := got.body["user"].(map[string]any)
	return "Bearer " + token, user
}

// submitApplication 送出一筆合法的申請，回傳回應內容和申請 id。
func submitApplication(t *testing.T, srv *httptest.Server, authorization string) (map[string]any, uuid.UUID) {
	t.Helper()
	got := call(t, srv, http.MethodPost, "/v1/designer-applications", authorization, validApplication)
	if got.status != http.StatusCreated {
		t.Fatalf("apply: %d %v", got.status, got.body)
	}
	raw, _ := got.body["id"].(string)
	id, err := uuid.Parse(raw)
	if err != nil {
		t.Fatalf("apply id = %q: %v", raw, err)
	}
	return got.body, id
}

// myApplication 取得最近一筆申請；回應的 application 為 null 時回傳 nil。
func myApplication(t *testing.T, srv *httptest.Server, authorization string) map[string]any {
	t.Helper()
	got := call(t, srv, http.MethodGet, "/v1/me/designer-application", authorization, "")
	if got.status != http.StatusOK {
		t.Fatalf("get application: %d %v", got.status, got.body)
	}
	raw, ok := got.body["application"]
	if !ok {
		t.Fatalf("get application: no application field in %v", got.body)
	}
	application, _ := raw.(map[string]any)
	return application
}

func TestDesignerApplicationRequiresLogin(t *testing.T) {
	srv, _ := newServer(t)
	wantProblem(t, call(t, srv, http.MethodPost, "/v1/designer-applications", "", validApplication), http.StatusUnauthorized, "UNAUTHENTICATED")
	wantProblem(t, call(t, srv, http.MethodGet, "/v1/me/designer-application", "", ""), http.StatusUnauthorized, "UNAUTHENTICATED")
}

func TestDesignerApplicationFlow(t *testing.T) {
	srv, designerSvc := newServer(t)
	authorization, user := registerUser(t, srv)
	if user["isDesigner"] != false {
		t.Fatalf("register user = %v, want isDesigner false", user)
	}
	if got := myApplication(t, srv, authorization); got != nil {
		t.Fatalf("application before applying = %v, want null", got)
	}

	created, id := submitApplication(t, srv, authorization)
	if created["status"] != "pending" || created["displayName"] != "Amy" || created["shopName"] != "Mori Hair" ||
		created["instagram"] != "amy" || !reflect.DeepEqual(created["skills"], []any{"hair", "makeup"}) {
		t.Fatalf("created = %v", created)
	}
	if createdAt, _ := created["createdAt"].(string); createdAt == "" {
		t.Fatalf("created = %v, want createdAt", created)
	}
	for _, field := range []string{"rejectionReason", "reviewedAt"} {
		if _, ok := created[field]; ok {
			t.Fatalf("created = %v, want no %s", created, field)
		}
	}
	wantProblem(t, call(t, srv, http.MethodPost, "/v1/designer-applications", authorization, validApplication), http.StatusConflict, "APPLICATION_PENDING")
	if got := myApplication(t, srv, authorization); got["id"] != id.String() {
		t.Fatalf("application = %v, want id %s", got, id)
	}

	if _, err := designerSvc.Approve(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	approved := myApplication(t, srv, authorization)
	if approved["status"] != "approved" {
		t.Fatalf("application after approval = %v, want status approved", approved)
	}
	if reviewedAt, _ := approved["reviewedAt"].(string); reviewedAt == "" {
		t.Fatalf("application after approval = %v, want reviewedAt", approved)
	}
	if _, ok := approved["rejectionReason"]; ok {
		t.Fatalf("application after approval = %v, want no rejectionReason", approved)
	}
	if me := call(t, srv, http.MethodGet, "/v1/me", authorization, ""); me.body["isDesigner"] != true {
		t.Fatalf("me after approval: %d %v", me.status, me.body)
	}
	login := call(t, srv, http.MethodPost, "/v1/auth/login", "", `{"email":"amy@example.com","password":"correct-horse"}`)
	if loggedIn, _ := login.body["user"].(map[string]any); loggedIn["isDesigner"] != true {
		t.Fatalf("login after approval: %d %v", login.status, login.body)
	}
	wantProblem(t, call(t, srv, http.MethodPost, "/v1/designer-applications", authorization, validApplication), http.StatusConflict, "ALREADY_DESIGNER")
}

func TestDesignerApplicationValidationErrors(t *testing.T) {
	srv, _ := newServer(t)
	authorization, _ := registerUser(t, srv)

	for body, code := range map[string]string{
		`{"displayName":"","shopName":"Mori Hair","instagram":"amy","skills":["hair"]}`:          "INVALID_DISPLAY_NAME",
		`{"displayName":"Amy\u0000","shopName":"Mori Hair","instagram":"amy","skills":["hair"]}`: "INVALID_DISPLAY_NAME",
		`{"displayName":"Amy","shopName":"","instagram":"amy","skills":["hair"]}`:                "INVALID_SHOP_NAME",
		`{"displayName":"Amy","shopName":"Mori Hair","instagram":"a b","skills":["hair"]}`:       "INVALID_INSTAGRAM",
		`{"displayName":"Amy","shopName":"Mori Hair","instagram":"amy","skills":[]}`:             "INVALID_SKILLS",
		`{"displayName":"Amy","shopName":"Mori Hair","instagram":"amy","skills":["cut"]}`:        "INVALID_SKILLS",
	} {
		got := call(t, srv, http.MethodPost, "/v1/designer-applications", authorization, body)
		wantProblem(t, got, http.StatusUnprocessableEntity, code)
	}
}

func TestRejectedApplicationShowsReason(t *testing.T) {
	srv, designerSvc := newServer(t)
	authorization, _ := registerUser(t, srv)
	_, id := submitApplication(t, srv, authorization)

	if _, err := designerSvc.Reject(context.Background(), id, "IG 找不到作品"); err != nil {
		t.Fatal(err)
	}
	got := myApplication(t, srv, authorization)
	if got["status"] != "rejected" || got["rejectionReason"] != "IG 找不到作品" {
		t.Fatalf("application = %v", got)
	}
	if reviewedAt, _ := got["reviewedAt"].(string); reviewedAt == "" {
		t.Fatalf("application = %v, want reviewedAt", got)
	}
}
