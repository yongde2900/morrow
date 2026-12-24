package handler_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"

	"github.com/yongde2900/morrow/server/internal/api/gen"
	"github.com/yongde2900/morrow/server/internal/domain/auth"
	"github.com/yongde2900/morrow/server/internal/domain/designer"
	"github.com/yongde2900/morrow/server/internal/domain/work"
	"github.com/yongde2900/morrow/server/internal/flow/account"
	"github.com/yongde2900/morrow/server/internal/handler"
	"github.com/yongde2900/morrow/server/internal/platform/db"
	"github.com/yongde2900/morrow/server/internal/platform/db/dbtest"
	"github.com/yongde2900/morrow/server/internal/platform/redis/redistest"
	"github.com/yongde2900/morrow/server/internal/platform/river"
)

// testEnv 是測試用的 API 伺服器和它共用的服務，讓測試直接審核申請、推進作品。
type testEnv struct {
	srv       *httptest.Server
	db        *db.DB
	designers *designer.Service
	works     *work.Service
	video     *fakeVideo
}

const webhookSecret = "whsec-test"

func newEnv(t *testing.T) *testEnv {
	t.Helper()
	d := dbtest.New(t)
	authSvc := auth.NewService(d, redistest.New(t))
	designerSvc := designer.NewService(d, authSvc)
	inserter, err := river.NewInserter(d)
	if err != nil {
		t.Fatal(err)
	}
	video := &fakeVideo{}
	workSvc := work.NewService(d, designerSvc, video, inserter)
	router, err := handler.NewRouter(
		handler.Config{MinSupportedAppVersion: "1.0.0", LatestAppVersion: "1.2.0", VideoWebhookSecret: webhookSecret},
		handler.Deps{
			Auth:     authSvc,
			Designer: designerSvc,
			Account:  account.NewService(authSvc, designerSvc, workSvc, 0),
			Work:     workSvc,
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(router)
	t.Cleanup(srv.Close)
	return &testEnv{srv: srv, db: d, designers: designerSvc, works: workSvc, video: video}
}

// newServer 回傳 API 伺服器，以及和它共用資料庫的 designer.Service，讓測試直接審核申請。
func newServer(t *testing.T) (*httptest.Server, *designer.Service) {
	t.Helper()
	env := newEnv(t)
	return env.srv, env.designers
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
	srv, _ := newServer(t)
	got := call(t, srv, http.MethodGet, "/v1/app/config", "", "")
	if got.status != http.StatusOK || got.body["minSupportedVersion"] != "1.0.0" || got.body["latestVersion"] != "1.2.0" {
		t.Fatalf("got %d %v", got.status, got.body)
	}
}

func TestRegisterMeLogoutFlow(t *testing.T) {
	srv, _ := newServer(t)

	reg := call(t, srv, http.MethodPost, "/v1/auth/register", "", `{"email":"Amy@Example.com","password":"correct-horse","nickname":" 小美 "}`)
	if reg.status != http.StatusCreated {
		t.Fatalf("register: %d %v", reg.status, reg.body)
	}
	token, _ := reg.body["token"].(string)
	user, _ := reg.body["user"].(map[string]any)
	if token == "" || user["email"] != "amy@example.com" || user["id"] == "" || user["createdAt"] == "" || user["nickname"] != "小美" {
		t.Fatalf("register body = %v", reg.body)
	}

	me := call(t, srv, http.MethodGet, "/v1/me", "Bearer "+token, "")
	if me.status != http.StatusOK || me.body["id"] != user["id"] || me.body["nickname"] != "小美" {
		t.Fatalf("me: %d %v", me.status, me.body)
	}
	if createdAt, _ := me.body["createdAt"].(string); !strings.HasSuffix(createdAt, "Z") {
		t.Fatalf("me createdAt = %q, want RFC 3339 UTC (Z suffix)", createdAt)
	}

	out := call(t, srv, http.MethodPost, "/v1/auth/logout", "Bearer "+token, "")
	if out.status != http.StatusNoContent {
		t.Fatalf("logout: %d %v", out.status, out.body)
	}

	wantProblem(t, call(t, srv, http.MethodGet, "/v1/me", "Bearer "+token, ""), http.StatusUnauthorized, "UNAUTHENTICATED")
}

func TestRegisterWithoutNicknameUsesEmail(t *testing.T) {
	srv, _ := newServer(t)
	reg := call(t, srv, http.MethodPost, "/v1/auth/register", "", `{"email":"Amy.Lin@example.com","password":"correct-horse"}`)
	user, _ := reg.body["user"].(map[string]any)
	if reg.status != http.StatusCreated || user["nickname"] != "amy.lin" {
		t.Fatalf("register: %d %v", reg.status, reg.body)
	}
}

func TestUpdateMeNickname(t *testing.T) {
	srv, _ := newServer(t)
	reg := call(t, srv, http.MethodPost, "/v1/auth/register", "", `{"email":"amy@example.com","password":"correct-horse","nickname":"Amy"}`)
	auth := "Bearer " + reg.body["token"].(string)

	got := call(t, srv, http.MethodPatch, "/v1/me", auth, `{"nickname":"小美"}`)
	if got.status != http.StatusOK || got.body["nickname"] != "小美" || got.body["email"] != "amy@example.com" || got.body["isDesigner"] != false {
		t.Fatalf("patch: %d %v", got.status, got.body)
	}
	if me := call(t, srv, http.MethodGet, "/v1/me", auth, ""); me.body["nickname"] != "小美" {
		t.Fatalf("me after patch: %v", me.body)
	}
	if same := call(t, srv, http.MethodPatch, "/v1/me", auth, `{}`); same.status != http.StatusOK || same.body["nickname"] != "小美" {
		t.Fatalf("empty patch: %d %v", same.status, same.body)
	}
	wantProblem(t, call(t, srv, http.MethodPatch, "/v1/me", auth, `{"nickname":"   "}`), http.StatusUnprocessableEntity, "INVALID_NICKNAME")
}

func TestLoginThenMe(t *testing.T) {
	srv, _ := newServer(t)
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
	srv, _ := newServer(t)
	for _, authorization := range []string{"", "Basic abc", "Bearer", "Bearer not-a-token"} {
		wantProblem(t, call(t, srv, http.MethodGet, "/v1/me", authorization, ""), http.StatusUnauthorized, "UNAUTHENTICATED")
		wantProblem(t, call(t, srv, http.MethodPost, "/v1/auth/logout", authorization, ""), http.StatusUnauthorized, "UNAUTHENTICATED")
	}
}

func TestAuthErrorsAreProblems(t *testing.T) {
	srv, _ := newServer(t)
	call(t, srv, http.MethodPost, "/v1/auth/register", "", `{"email":"amy@example.com","password":"correct-horse"}`)

	wantProblem(t, call(t, srv, http.MethodPost, "/v1/auth/register", "", `{"email":"amy@example.com","password":"correct-horse"}`), http.StatusConflict, "EMAIL_TAKEN")
	wantProblem(t, call(t, srv, http.MethodPost, "/v1/auth/register", "", `{"email":"not-an-email","password":"correct-horse"}`), http.StatusUnprocessableEntity, "INVALID_EMAIL")
	wantProblem(t, call(t, srv, http.MethodPost, "/v1/auth/register", "", `{"email":"bob@example.com","password":"short"}`), http.StatusUnprocessableEntity, "WEAK_PASSWORD")
	wantProblem(t, call(t, srv, http.MethodPost, "/v1/auth/register", "", `{"email":"cat@example.com","password":"correct-horse","nickname":"`+strings.Repeat("暱", 31)+`"}`), http.StatusUnprocessableEntity, "INVALID_NICKNAME")
	wantProblem(t, call(t, srv, http.MethodPost, "/v1/auth/login", "", `{"email":"amy@example.com","password":"wrong-horse"}`), http.StatusUnauthorized, "INVALID_CREDENTIALS")
	wantProblem(t, call(t, srv, http.MethodPost, "/v1/auth/login", "", `{"email":`), http.StatusBadRequest, "BAD_REQUEST")
}

// minimalValue 產生符合 schema 型別、必填欄位和 enum 的最小值。
func minimalValue(schema *openapi3.Schema) any {
	switch {
	case len(schema.Enum) > 0:
		return schema.Enum[0]
	case schema.Type.Is(openapi3.TypeObject):
		object := map[string]any{}
		for _, name := range schema.Required {
			object[name] = minimalValue(schema.Properties[name].Value)
		}
		return object
	case schema.Type.Is(openapi3.TypeArray):
		return []any{}
	case schema.Type.Is(openapi3.TypeBoolean):
		return false
	case schema.Type.Is(openapi3.TypeInteger), schema.Type.Is(openapi3.TypeNumber):
		return 0
	default:
		return "x"
	}
}

// 依規格逐一檢查：所有標示 bearerAuth 的 operation，沒帶 token 都必須回 401。
// 之後新增的 endpoint 只要在規格上標示 bearerAuth，就會自動被這個測試涵蓋。
func TestEveryBearerOperationRejectsMissingToken(t *testing.T) {
	spec, err := gen.GetSpec()
	if err != nil {
		t.Fatal(err)
	}
	srv, _ := newServer(t)
	pathParam := regexp.MustCompile(`\{[^}]+\}`)

	checked := 0
	for path, item := range spec.Paths.Map() {
		for method, op := range item.Operations() {
			reqs := spec.Security
			if op.Security != nil {
				reqs = *op.Security
			}
			protected := false
			for _, req := range reqs {
				if _, ok := req["bearerAuth"]; ok {
					protected = true
				}
			}
			if !protected {
				continue
			}
			checked++
			// 路徑參數用合法的 UUID 填入；body 依規格產生，避免在認證之前就被請求驗證擋下回 400。
			target := pathParam.ReplaceAllString(path, "00000000-0000-0000-0000-000000000000")
			// 必填的 query 參數也要填，否則會在認證之前被請求驗證擋下。
			query := url.Values{}
			for _, p := range op.Parameters {
				if p.Value.In == "query" && p.Value.Required {
					query.Set(p.Value.Name, fmt.Sprint(minimalValue(p.Value.Schema.Value)))
				}
			}
			if len(query) > 0 {
				target += "?" + query.Encode()
			}
			body := ""
			if op.RequestBody != nil {
				raw, err := json.Marshal(minimalValue(op.RequestBody.Value.Content["application/json"].Schema.Value))
				if err != nil {
					t.Fatal(err)
				}
				body = string(raw)
			}
			got := call(t, srv, method, target, "", body)
			if got.status != http.StatusUnauthorized || got.body["code"] != "UNAUTHENTICATED" {
				t.Errorf("%s %s without token = %d %v, want 401 UNAUTHENTICATED", method, path, got.status, got.body)
			}
		}
	}
	if checked == 0 {
		t.Fatal("no bearerAuth operations found in the spec")
	}
}
