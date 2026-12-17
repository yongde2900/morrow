package handler_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/google/uuid"
	"github.com/uptrace/bun"

	"github.com/yongde2900/morrow/server/internal/domain/designer"
)

const validApplication = `{"displayName":"Amy","shopName":"Mori Hair","instagram":"@Amy","skills":["makeup","hair"]}`

// registerUser 註冊一個新帳號，回傳 Authorization header 和回應裡的 user。
func registerUser(t *testing.T, srv *httptest.Server) (string, map[string]any) {
	t.Helper()
	return registerUserWith(t, srv, "amy@example.com")
}

// registerUserWith 用指定的 email 註冊，同一個測試要兩個帳號時用。
func registerUserWith(t *testing.T, srv *httptest.Server, email string) (string, map[string]any) {
	t.Helper()
	got := call(t, srv, http.MethodPost, "/v1/auth/register", "", `{"email":"`+email+`","password":"correct-horse"}`)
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

// registerDesigner 註冊帳號並核准成設計師，回傳 Authorization header 和 user id。
func registerDesigner(t *testing.T, srv *httptest.Server, designerSvc *designer.Service) (string, string) {
	t.Helper()
	authorization, user := registerUser(t, srv)
	_, id := submitApplication(t, srv, authorization)
	if _, err := designerSvc.Approve(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	userID, _ := user["id"].(string)
	return authorization, userID
}

func TestDesignerPageRequiresLogin(t *testing.T) {
	srv, _ := newServer(t)
	wantProblem(t, call(t, srv, http.MethodGet, "/v1/designers/"+uuid.NewString(), "", ""), http.StatusUnauthorized, "UNAUTHENTICATED")
	wantProblem(t, call(t, srv, http.MethodPut, "/v1/me/designer/contact", "", `{}`), http.StatusUnauthorized, "UNAUTHENTICATED")
}

func TestDesignerProfileOmitsEmptyFields(t *testing.T) {
	srv, designerSvc := newServer(t)
	authorization, userID := registerDesigner(t, srv, designerSvc)

	got := call(t, srv, http.MethodGet, "/v1/designers/"+userID, authorization, "")

	want := map[string]any{
		"userId": userID, "displayName": "Amy", "instagram": "amy",
		"skills": []any{"hair", "makeup"}, "services": []any{},
	}
	if got.status != http.StatusOK || !reflect.DeepEqual(got.body, want) {
		t.Fatalf("profile: %d %v, want %v", got.status, got.body, want)
	}
}

func TestUpdateDesignerContact(t *testing.T) {
	srv, designerSvc := newServer(t)
	authorization, userID := registerDesigner(t, srv, designerSvc)

	got := call(t, srv, http.MethodPut, "/v1/me/designer/contact", authorization,
		`{"lineId":"Amber.Mori","phone":"0912-345 678","bookingUrl":"https://example.com/book"}`)

	want := map[string]any{"lineId": "amber.mori", "phone": "0912345678", "bookingUrl": "https://example.com/book"}
	if got.status != http.StatusOK || !reflect.DeepEqual(got.body, want) {
		t.Fatalf("update: %d %v, want %v", got.status, got.body, want)
	}
	profile := call(t, srv, http.MethodGet, "/v1/designers/"+userID, authorization, "")
	for field, value := range want {
		if profile.body[field] != value {
			t.Fatalf("profile = %v, want %s %v", profile.body, field, value)
		}
	}
	if _, ok := profile.body["instagram"]; ok {
		t.Fatalf("profile = %v, want instagram cleared", profile.body)
	}

	invalid := call(t, srv, http.MethodPut, "/v1/me/designer/contact", authorization, `{"phone":"123"}`)
	wantProblem(t, invalid, http.StatusUnprocessableEntity, "INVALID_PHONE")
}

func TestUpdateDesignerContactRequiresDesigner(t *testing.T) {
	srv, _ := newServer(t)
	authorization, _ := registerUser(t, srv)

	got := call(t, srv, http.MethodPut, "/v1/me/designer/contact", authorization, `{}`)
	wantProblem(t, got, http.StatusForbidden, "NOT_DESIGNER")
}

func TestDesignerProfileNotFound(t *testing.T) {
	env := newEnv(t)
	srv, designerSvc := env.srv, env.designers
	authorization, userID := registerDesigner(t, srv, designerSvc)

	for _, id := range []string{uuid.NewString(), "not-a-uuid"} {
		got := call(t, srv, http.MethodGet, "/v1/designers/"+id, authorization, "")
		wantProblem(t, got, http.StatusNotFound, "DESIGNER_NOT_FOUND")
	}
	if err := env.db.RunInTx(context.Background(), func(ctx context.Context, tx bun.Tx) error {
		return designerSvc.HideUser(ctx, tx, uuid.MustParse(userID))
	}); err != nil {
		t.Fatal(err)
	}
	got := call(t, srv, http.MethodGet, "/v1/designers/"+userID, authorization, "")
	wantProblem(t, got, http.StatusNotFound, "DESIGNER_NOT_FOUND")
	if err := env.db.RunInTx(context.Background(), func(ctx context.Context, tx bun.Tx) error {
		return designerSvc.UnhideUser(ctx, tx, uuid.MustParse(userID))
	}); err != nil {
		t.Fatal(err)
	}
	if got := call(t, srv, http.MethodGet, "/v1/designers/"+userID, authorization, ""); got.status != http.StatusOK {
		t.Fatalf("profile after unhide: %d %v", got.status, got.body)
	}
}

func TestDesignerServicesRequireLogin(t *testing.T) {
	srv, _ := newServer(t)
	path := "/v1/me/designer/services"
	body := `{"name":"剪髮","price":800,"priceIsStarting":false}`
	for _, c := range []struct{ method, path, body string }{
		{http.MethodPost, path, body},
		{http.MethodPut, path + "/" + uuid.NewString(), body},
		{http.MethodDelete, path + "/" + uuid.NewString(), ""},
		{http.MethodPut, path + "/order", `{"serviceIds":[]}`},
	} {
		wantProblem(t, call(t, srv, c.method, c.path, "", c.body), http.StatusUnauthorized, "UNAUTHENTICATED")
	}
}

func TestDesignerServicesFlow(t *testing.T) {
	srv, designerSvc := newServer(t)
	authorization, userID := registerDesigner(t, srv, designerSvc)
	path := "/v1/me/designer/services"

	first := call(t, srv, http.MethodPost, path, authorization, `{"name":"剪髮","durationMinutes":60,"price":800,"priceIsStarting":true}`)
	firstID, _ := first.body["id"].(string)
	want := map[string]any{"id": firstID, "name": "剪髮", "durationMinutes": float64(60), "price": float64(800), "priceIsStarting": true}
	if first.status != http.StatusCreated || firstID == "" || !reflect.DeepEqual(first.body, want) {
		t.Fatalf("create: %d %v, want %v", first.status, first.body, want)
	}
	second := call(t, srv, http.MethodPost, path, authorization, `{"name":"染髮","price":2000,"priceIsStarting":false}`)
	secondID, _ := second.body["id"].(string)

	updated := call(t, srv, http.MethodPut, path+"/"+firstID, authorization, `{"name":"洗剪","price":900,"priceIsStarting":false}`)
	want = map[string]any{"id": firstID, "name": "洗剪", "price": float64(900), "priceIsStarting": false}
	if updated.status != http.StatusOK || !reflect.DeepEqual(updated.body, want) {
		t.Fatalf("update: %d %v, want %v", updated.status, updated.body, want)
	}

	// "order" 不能被當成 serviceId。
	ordered := call(t, srv, http.MethodPut, path+"/order", authorization, `{"serviceIds":["`+secondID+`","`+firstID+`"]}`)
	wantList := map[string]any{"services": []any{second.body, updated.body}}
	if ordered.status != http.StatusOK || !reflect.DeepEqual(ordered.body, wantList) {
		t.Fatalf("reorder: %d %v, want %v", ordered.status, ordered.body, wantList)
	}

	deleted := call(t, srv, http.MethodDelete, path+"/"+secondID, authorization, "")
	if deleted.status != http.StatusNoContent || deleted.body != nil {
		t.Fatalf("delete: %d %v", deleted.status, deleted.body)
	}
	profile := call(t, srv, http.MethodGet, "/v1/designers/"+userID, authorization, "")
	if !reflect.DeepEqual(profile.body["services"], []any{updated.body}) {
		t.Fatalf("profile services = %v", profile.body["services"])
	}
}

func TestDesignerProfileOmitsNullDuration(t *testing.T) {
	srv, designerSvc := newServer(t)
	authorization, userID := registerDesigner(t, srv, designerSvc)
	created := call(t, srv, http.MethodPost, "/v1/me/designer/services", authorization, `{"name":"染髮","price":2000,"priceIsStarting":false}`)
	if created.status != http.StatusCreated {
		t.Fatalf("create: %d %v", created.status, created.body)
	}

	profile := call(t, srv, http.MethodGet, "/v1/designers/"+userID, authorization, "")

	services, _ := profile.body["services"].([]any)
	if len(services) != 1 {
		t.Fatalf("profile: %d %v, want one service", profile.status, profile.body)
	}
	service, _ := services[0].(map[string]any)
	if _, ok := service["durationMinutes"]; ok || service["name"] != "染髮" {
		t.Fatalf("service = %v, want 染髮 without durationMinutes", service)
	}
}

func TestDesignerServicesErrors(t *testing.T) {
	srv, designerSvc := newServer(t)
	authorization, _ := registerDesigner(t, srv, designerSvc)
	path := "/v1/me/designer/services"
	body := `{"name":"剪髮","price":800,"priceIsStarting":false}`

	invalid := call(t, srv, http.MethodPost, path, authorization, `{"name":"","price":800,"priceIsStarting":false}`)
	wantProblem(t, invalid, http.StatusUnprocessableEntity, "INVALID_SERVICE_NAME")
	for _, order := range []string{`["not-a-uuid"]`, `["` + uuid.NewString() + `"]`} {
		got := call(t, srv, http.MethodPut, path+"/order", authorization, `{"serviceIds":`+order+`}`)
		wantProblem(t, got, http.StatusUnprocessableEntity, "INVALID_SERVICE_ORDER")
	}
	for _, id := range []string{uuid.NewString(), "not-a-uuid"} {
		wantProblem(t, call(t, srv, http.MethodPut, path+"/"+id, authorization, body), http.StatusNotFound, "SERVICE_NOT_FOUND")
		wantProblem(t, call(t, srv, http.MethodDelete, path+"/"+id, authorization, ""), http.StatusNotFound, "SERVICE_NOT_FOUND")
	}
	for range 30 {
		if got := call(t, srv, http.MethodPost, path, authorization, body); got.status != http.StatusCreated {
			t.Fatalf("create: %d %v", got.status, got.body)
		}
	}
	wantProblem(t, call(t, srv, http.MethodPost, path, authorization, body), http.StatusConflict, "TOO_MANY_SERVICES")

	other := call(t, srv, http.MethodPost, "/v1/auth/register", "", `{"email":"bob@example.com","password":"correct-horse"}`)
	token, _ := other.body["token"].(string)
	for _, c := range []struct{ method, path, body string }{
		{http.MethodPost, path, body},
		{http.MethodPut, path + "/" + uuid.NewString(), body},
		{http.MethodDelete, path + "/" + uuid.NewString(), ""},
		{http.MethodPut, path + "/order", `{"serviceIds":[]}`},
	} {
		wantProblem(t, call(t, srv, c.method, c.path, "Bearer "+token, c.body), http.StatusForbidden, "NOT_DESIGNER")
	}
}
