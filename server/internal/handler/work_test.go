package handler_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/uptrace/bun"

	"github.com/yongde2900/morrow/server/internal/platform/cloudflare"
)

const validWork = `{"description":"夏日挑染","tags":["挑染","短髮"],"coverTimeMs":1500,"sizeBytes":52428800}`

func createWork(t *testing.T, srv *httptest.Server, authorization, body string) response {
	t.Helper()
	got := call(t, srv, http.MethodPost, "/v1/me/works", authorization, body)
	if got.status != http.StatusCreated {
		t.Fatalf("create work: %d %v", got.status, got.body)
	}
	return got
}

// videoIDOf 從資料庫查出作品的影片 id。
func videoIDOf(t *testing.T, env *testEnv, id uuid.UUID) string {
	t.Helper()
	var videoID string
	err := env.db.Bun().QueryRowContext(context.Background(), "SELECT video_id FROM works WHERE id = ?", id).Scan(&videoID)
	if err != nil {
		t.Fatal(err)
	}
	return videoID
}

// publishWork 讓作品轉檔完成並通過審核；River 的工作不在測試裡執行，所以直接呼叫。
func publishWork(t *testing.T, env *testEnv, created response) {
	t.Helper()
	id := uuid.MustParse(workID(created))
	videoID := videoIDOf(t, env, id)
	ctx := context.Background()
	ev := cloudflare.Event{VideoID: videoID, Ready: true, Duration: 12500 * time.Millisecond, Width: 1080, Height: 1920}
	if err := env.works.HandleVideoEvent(ctx, ev); err != nil {
		t.Fatal(err)
	}
	if err := env.works.Moderate(ctx, id); err != nil {
		t.Fatal(err)
	}
}

func workID(created response) string {
	return created.body["work"].(map[string]any)["id"].(string)
}

func TestWorkEndpointsRequireLogin(t *testing.T) {
	srv, _ := newServer(t)
	id := uuid.NewString()
	for _, c := range []struct{ method, path, body string }{
		{http.MethodGet, "/v1/style-tags?category=hair", ""},
		{http.MethodPost, "/v1/me/works", validWork},
		{http.MethodGet, "/v1/me/works", ""},
		{http.MethodDelete, "/v1/me/works/" + id, ""},
		{http.MethodGet, "/v1/designers/" + id + "/works", ""},
		{http.MethodGet, "/v1/works/" + id, ""},
		{http.MethodGet, "/v1/feed", ""},
	} {
		wantProblem(t, call(t, srv, c.method, c.path, "", c.body), http.StatusUnauthorized, "UNAUTHENTICATED")
	}
}

func TestCreateMyWork(t *testing.T) {
	env := newEnv(t)
	authorization, userID := registerDesigner(t, env.srv, env.designers)

	got := createWork(t, env.srv, authorization, validWork)

	if got.body["uploadUrl"] != "https://upload.example.com/video-1" {
		t.Fatalf("uploadUrl = %v", got.body["uploadUrl"])
	}
	w := got.body["work"].(map[string]any)
	if w["status"] != "processing" || w["description"] != "夏日挑染" {
		t.Fatalf("work = %v", w)
	}
	for _, field := range []string{"coverUrl", "playbackUrl", "durationMs", "publishedAt", "failureReason", "hiddenReason", "service"} {
		if _, ok := w[field]; ok {
			t.Errorf("new work has %s = %v, want it omitted", field, w[field])
		}
	}
	if designer := w["designer"].(map[string]any); designer["userId"] != userID || designer["displayName"] != "Amy" {
		t.Fatalf("designer = %v", designer)
	}
	var names []any
	for _, tag := range w["tags"].([]any) {
		names = append(names, tag.(map[string]any)["name"])
	}
	if !reflect.DeepEqual(names, []any{"挑染", "短髮"}) {
		t.Fatalf("tags = %v, want in the order given", names)
	}
}

func TestCreateMyWorkWithService(t *testing.T) {
	env := newEnv(t)
	authorization, _ := registerDesigner(t, env.srv, env.designers)
	svc := call(t, env.srv, http.MethodPost, "/v1/me/designer/services", authorization, `{"name":"染髮","durationMinutes":90,"price":2000,"priceIsStarting":true}`)

	got := createWork(t, env.srv, authorization, `{"tags":["挑染"],"serviceId":"`+svc.body["id"].(string)+`","coverTimeMs":0,"sizeBytes":1}`)

	want := map[string]any{"id": svc.body["id"], "name": "染髮", "durationMinutes": float64(90), "price": float64(2000), "priceIsStarting": true}
	if w := got.body["work"].(map[string]any); !reflect.DeepEqual(w["service"], want) || w["description"] != "" {
		t.Fatalf("work = %v, want service %v and empty description", w, want)
	}

	wantProblem(t, call(t, env.srv, http.MethodPost, "/v1/me/works", authorization,
		`{"tags":["挑染"],"serviceId":"not-a-uuid","coverTimeMs":0,"sizeBytes":1}`), http.StatusNotFound, "SERVICE_NOT_FOUND")
}

func TestCreateMyWorkErrors(t *testing.T) {
	env := newEnv(t)
	authorization, _ := registerDesigner(t, env.srv, env.designers)
	other, _ := registerUserWith(t, env.srv, "bob@example.com")

	wantProblem(t, call(t, env.srv, http.MethodPost, "/v1/me/works", other, validWork), http.StatusForbidden, "NOT_DESIGNER")

	invalidTag := call(t, env.srv, http.MethodPost, "/v1/me/works", authorization, `{"tags":["挑染","a b"],"coverTimeMs":0,"sizeBytes":1}`)
	wantProblem(t, invalidTag, http.StatusUnprocessableEntity, "INVALID_TAG")
	if invalidTag.body["detail"] != "a b" {
		t.Fatalf("detail = %v, want the offending tag", invalidTag.body["detail"])
	}

	wantProblem(t, call(t, env.srv, http.MethodPost, "/v1/me/works", authorization, `{"tags":[],"coverTimeMs":0,"sizeBytes":1}`), http.StatusUnprocessableEntity, "INVALID_TAGS")
	wantProblem(t, call(t, env.srv, http.MethodPost, "/v1/me/works", authorization, `{"tags":["a"],"coverTimeMs":120001,"sizeBytes":1}`), http.StatusUnprocessableEntity, "INVALID_COVER_TIME")
	wantProblem(t, call(t, env.srv, http.MethodPost, "/v1/me/works", authorization, `{"tags":["a"],"coverTimeMs":0,"sizeBytes":1073741825}`), http.StatusRequestEntityTooLarge, "VIDEO_TOO_LARGE")
	wantProblem(t, call(t, env.srv, http.MethodPost, "/v1/me/works", authorization, `{"tags":["a"],"coverTimeMs":0,"sizeBytes":1.5}`), http.StatusBadRequest, "BAD_REQUEST")
	wantProblem(t, call(t, env.srv, http.MethodPost, "/v1/me/works", authorization, `{"tags":["a"],"coverTimeMs":0}`), http.StatusBadRequest, "BAD_REQUEST")
}

func TestCancelMyWork(t *testing.T) {
	env := newEnv(t)
	authorization, _ := registerDesigner(t, env.srv, env.designers)
	cancelled := createWork(t, env.srv, authorization, validWork)
	published := createWork(t, env.srv, authorization, validWork)
	publishWork(t, env, published)

	got := call(t, env.srv, http.MethodDelete, "/v1/me/works/"+workID(cancelled), authorization, "")
	if got.status != http.StatusNoContent || got.body != nil {
		t.Fatalf("cancel: %d %v", got.status, got.body)
	}
	wantProblem(t, call(t, env.srv, http.MethodDelete, "/v1/me/works/"+workID(cancelled), authorization, ""), http.StatusNotFound, "WORK_NOT_FOUND")
	wantProblem(t, call(t, env.srv, http.MethodDelete, "/v1/me/works/not-a-uuid", authorization, ""), http.StatusNotFound, "WORK_NOT_FOUND")
	if got := call(t, env.srv, http.MethodDelete, "/v1/me/works/"+workID(published), authorization, ""); got.status != http.StatusNoContent {
		t.Fatalf("delete published: %d %v", got.status, got.body)
	}
}

func TestPublishedWorkIsVisible(t *testing.T) {
	env := newEnv(t)
	authorization, userID := registerDesigner(t, env.srv, env.designers)
	created := createWork(t, env.srv, authorization, validWork)
	id := workID(created)
	// 還沒發布時，別人看不到。
	wantProblem(t, call(t, env.srv, http.MethodGet, "/v1/works/"+id, authorization, ""), http.StatusNotFound, "WORK_NOT_FOUND")

	publishWork(t, env, created)

	got := call(t, env.srv, http.MethodGet, "/v1/works/"+id, authorization, "")
	if got.status != http.StatusOK {
		t.Fatalf("get work: %d %v", got.status, got.body)
	}
	if got.body["coverUrl"] != "https://video.example.com/video-1/thumbnails/thumbnail.jpg?time=1500ms" ||
		got.body["playbackUrl"] != "https://video.example.com/video-1/manifest.m3u8" ||
		got.body["durationMs"] != float64(12500) || got.body["status"] != "published" {
		t.Fatalf("work = %v", got.body)
	}
	if publishedAt, _ := got.body["publishedAt"].(string); publishedAt == "" {
		t.Fatalf("publishedAt = %v", got.body["publishedAt"])
	}
	if d := got.body["designer"].(map[string]any); d["displayName"] != "Amy" {
		t.Fatalf("designer = %v", d)
	}
	for _, field := range []string{"service", "failureReason", "hiddenReason"} {
		if _, ok := got.body[field]; ok {
			t.Errorf("work has %s = %v, want it omitted", field, got.body[field])
		}
	}

	list := call(t, env.srv, http.MethodGet, "/v1/designers/"+userID+"/works", authorization, "")
	if items, _ := list.body["items"].([]any); list.status != http.StatusOK || len(items) != 1 || !reflect.DeepEqual(items[0], got.body) {
		t.Fatalf("designer works: %d %v, want [%v]", list.status, list.body, got.body)
	}
	if _, ok := list.body["nextCursor"]; ok {
		t.Fatalf("nextCursor = %v, want it omitted on the last page", list.body["nextCursor"])
	}

	wantProblem(t, call(t, env.srv, http.MethodGet, "/v1/works/not-a-uuid", authorization, ""), http.StatusNotFound, "WORK_NOT_FOUND")
	wantProblem(t, call(t, env.srv, http.MethodGet, "/v1/designers/not-a-uuid/works", authorization, ""), http.StatusNotFound, "DESIGNER_NOT_FOUND")
}

func TestFeedListsPublishedWorksNewestFirst(t *testing.T) {
	env := newEnv(t)
	amy, _ := registerDesigner(t, env.srv, env.designers)
	bob, _ := registerUserWith(t, env.srv, "bob@example.com")
	_, applicationID := submitApplication(t, env.srv, bob)
	if _, err := env.designers.Approve(context.Background(), applicationID); err != nil {
		t.Fatal(err)
	}
	first := createWork(t, env.srv, amy, validWork)
	second := createWork(t, env.srv, bob, validWork)
	createWork(t, env.srv, amy, validWork) // 還在 processing
	publishWork(t, env, first)
	publishWork(t, env, second)

	got := call(t, env.srv, http.MethodGet, "/v1/feed", amy, "")

	items, _ := got.body["items"].([]any)
	if got.status != http.StatusOK || len(items) != 2 {
		t.Fatalf("feed: %d %v", got.status, got.body)
	}
	if items[0].(map[string]any)["id"] != workID(second) || items[1].(map[string]any)["id"] != workID(first) {
		t.Errorf("order = %v, want newest first", items)
	}
	for _, it := range items {
		w := it.(map[string]any)
		for _, field := range []string{"coverUrl", "playbackUrl", "publishedAt"} {
			if s, _ := w[field].(string); s == "" {
				t.Errorf("%s = %v", field, w[field])
			}
		}
		if d, _ := w["designer"].(map[string]any); d["displayName"] == nil {
			t.Errorf("designer = %v", w["designer"])
		}
	}

	wantProblem(t, call(t, env.srv, http.MethodGet, "/v1/feed?cursor=bad", amy, ""), http.StatusUnprocessableEntity, "INVALID_CURSOR")
}

func TestListMyWorksShowsEveryStatus(t *testing.T) {
	env := newEnv(t)
	authorization, _ := registerDesigner(t, env.srv, env.designers)
	processing := createWork(t, env.srv, authorization, validWork)
	failed := createWork(t, env.srv, authorization, validWork)
	hidden := createWork(t, env.srv, authorization, validWork)
	publishWork(t, env, hidden)
	for _, q := range []string{
		"UPDATE works SET status = 'failed', failure_reason = 'not_vertical' WHERE id = '" + workID(failed) + "'",
		"UPDATE works SET status = 'hidden', hidden_reason = '違規內容' WHERE id = '" + workID(hidden) + "'",
	} {
		if _, err := env.db.Bun().ExecContext(context.Background(), q); err != nil {
			t.Fatal(err)
		}
	}

	got := call(t, env.srv, http.MethodGet, "/v1/me/works", authorization, "")

	items, _ := got.body["items"].([]any)
	if got.status != http.StatusOK || len(items) != 3 {
		t.Fatalf("my works: %d %v", got.status, got.body)
	}
	byID := map[string]map[string]any{}
	for _, it := range items {
		w := it.(map[string]any)
		byID[w["id"].(string)] = w
	}
	if w := byID[workID(processing)]; w["status"] != "processing" || w["coverUrl"] != nil || w["playbackUrl"] != nil {
		t.Errorf("processing = %v", w)
	}
	if w := byID[workID(failed)]; w["status"] != "failed" || w["failureReason"] != "not_vertical" {
		t.Errorf("failed = %v", w)
	}
	if w := byID[workID(hidden)]; w["status"] != "hidden" || w["hiddenReason"] != "違規內容" ||
		w["coverUrl"] != "https://video.example.com/signed/video-3/thumbnails/thumbnail.jpg?time=1500ms" ||
		w["playbackUrl"] != "https://video.example.com/signed/video-3/manifest.m3u8" {
		t.Errorf("hidden = %v", w)
	}

	wantProblem(t, call(t, env.srv, http.MethodGet, "/v1/me/works?cursor=bad", authorization, ""), http.StatusUnprocessableEntity, "INVALID_CURSOR")
}

func TestListStyleTags(t *testing.T) {
	env := newEnv(t)
	authorization, _ := registerDesigner(t, env.srv, env.designers)
	created := createWork(t, env.srv, authorization, `{"tags":["剪髮","染髮"],"coverTimeMs":0,"sizeBytes":1}`)
	publishWork(t, env, created)

	got := call(t, env.srv, http.MethodGet, "/v1/style-tags?category=hair&q=%E5%89%AA", authorization, "")

	// 資料庫裡原本就有「層次剪」這類標籤；剪髮以「剪」開頭，排在前面。
	items, _ := got.body["items"].([]any)
	if got.status != http.StatusOK || len(items) < 2 {
		t.Fatalf("style tags: %d %v", got.status, got.body)
	}
	tag := items[0].(map[string]any)
	if tag["name"] != "剪髮" || tag["workCount"] != float64(1) || tag["id"] == "" {
		t.Fatalf("tag = %v", tag)
	}
	for _, it := range items {
		if name, _ := it.(map[string]any)["name"].(string); !strings.Contains(name, "剪") {
			t.Errorf("tag %q does not contain the query", name)
		}
	}

	wantProblem(t, call(t, env.srv, http.MethodGet, "/v1/style-tags?category=nail", authorization, ""), http.StatusBadRequest, "BAD_REQUEST")
	wantProblem(t, call(t, env.srv, http.MethodGet, "/v1/style-tags", authorization, ""), http.StatusBadRequest, "BAD_REQUEST")
}

// 解除下架時如果沒有清掉 hidden_reason，下架原因也不能出現在公開的作品上。
func TestPublishedWorkOmitsStaleHiddenReason(t *testing.T) {
	env := newEnv(t)
	authorization, _ := registerDesigner(t, env.srv, env.designers)
	created := createWork(t, env.srv, authorization, validWork)
	publishWork(t, env, created)
	if _, err := env.db.Bun().ExecContext(context.Background(), "UPDATE works SET hidden_reason = '舊的下架原因' WHERE id = ?", workID(created)); err != nil {
		t.Fatal(err)
	}

	got := call(t, env.srv, http.MethodGet, "/v1/works/"+workID(created), authorization, "")

	if got.status != http.StatusOK || got.body["status"] != "published" {
		t.Fatalf("get work: %d %v", got.status, got.body)
	}
	if reason, ok := got.body["hiddenReason"]; ok {
		t.Fatalf("hiddenReason = %v, want it omitted", reason)
	}
}

func TestHiddenWorkIsVisibleToItsDesignerOnly(t *testing.T) {
	env := newEnv(t)
	authorization, _ := registerDesigner(t, env.srv, env.designers)
	other, _ := registerUserWith(t, env.srv, "other@example.com")
	created := createWork(t, env.srv, authorization, validWork)
	publishWork(t, env, created)
	id := workID(created)
	if _, err := env.db.Bun().ExecContext(context.Background(), "UPDATE works SET status = 'hidden', hidden_reason = '違規內容' WHERE id = ?", id); err != nil {
		t.Fatal(err)
	}

	got := call(t, env.srv, http.MethodGet, "/v1/works/"+id, authorization, "")
	if got.status != http.StatusOK || got.body["status"] != "hidden" || got.body["hiddenReason"] != "違規內容" ||
		got.body["coverUrl"] != "https://video.example.com/signed/video-1/thumbnails/thumbnail.jpg?time=1500ms" ||
		got.body["playbackUrl"] != "https://video.example.com/signed/video-1/manifest.m3u8" {
		t.Fatalf("designer gets hidden work: %d %v", got.status, got.body)
	}
	wantProblem(t, call(t, env.srv, http.MethodGet, "/v1/works/"+id, other, ""), http.StatusNotFound, "WORK_NOT_FOUND")
}

func TestManageMyWork(t *testing.T) {
	env := newEnv(t)
	authorization, userID := registerDesigner(t, env.srv, env.designers)
	other, _ := registerUserWith(t, env.srv, "other@example.com")
	created := createWork(t, env.srv, authorization, validWork)
	publishWork(t, env, created)
	id := workID(created)
	path := "/v1/me/works/" + id

	pinned := call(t, env.srv, http.MethodPatch, path, authorization, `{"pinned":true}`)
	if pinned.status != http.StatusOK || pinned.body["pinned"] != true || pinned.body["unlisted"] != false {
		t.Fatalf("pin: %d %v", pinned.status, pinned.body)
	}
	unlisted := call(t, env.srv, http.MethodPatch, path, authorization, `{"unlisted":true}`)
	if unlisted.status != http.StatusOK || unlisted.body["unlisted"] != true || unlisted.body["pinned"] != false ||
		unlisted.body["playbackUrl"] != "https://video.example.com/signed/video-1/manifest.m3u8" {
		t.Fatalf("unlist: %d %v", unlisted.status, unlisted.body)
	}
	if list := call(t, env.srv, http.MethodGet, "/v1/designers/"+userID+"/works", other, ""); len(list.body["items"].([]any)) != 0 {
		t.Fatalf("public list after unlist = %v", list.body)
	}
	wantProblem(t, call(t, env.srv, http.MethodGet, "/v1/works/"+id, other, ""), http.StatusNotFound, "WORK_NOT_FOUND")
	if mine := call(t, env.srv, http.MethodGet, "/v1/me/works?filter=unlisted", authorization, ""); len(mine.body["items"].([]any)) != 1 {
		t.Fatalf("filter=unlisted = %v", mine.body)
	}
	if mine := call(t, env.srv, http.MethodGet, "/v1/me/works?filter=published", authorization, ""); len(mine.body["items"].([]any)) != 0 {
		t.Fatalf("filter=published = %v", mine.body)
	}
	wantProblem(t, call(t, env.srv, http.MethodPatch, path, other, `{"pinned":true}`), http.StatusNotFound, "WORK_NOT_FOUND")
	wantProblem(t, call(t, env.srv, http.MethodPatch, path, authorization, `{"unlisted":true,"pinned":true}`), http.StatusConflict, "WORK_STATUS_CONFLICT")

	deleted := call(t, env.srv, http.MethodDelete, path, authorization, "")
	if deleted.status != http.StatusNoContent {
		t.Fatalf("delete: %d %v", deleted.status, deleted.body)
	}
	wantProblem(t, call(t, env.srv, http.MethodDelete, path, authorization, ""), http.StatusNotFound, "WORK_NOT_FOUND")
}

func TestUpdateMyWorkContent(t *testing.T) {
	env := newEnv(t)
	authorization, _ := registerDesigner(t, env.srv, env.designers)
	other, _ := registerUserWith(t, env.srv, "other@example.com")
	created := createWork(t, env.srv, authorization, validWork)
	id := workID(created)
	path := "/v1/me/works/" + id + "/content"
	body := `{"description":"改過的描述","tags":["層次剪"],"coverTimeMs":3000}`

	wantProblem(t, call(t, env.srv, http.MethodPut, path, authorization, body), http.StatusConflict, "WORK_STATUS_CONFLICT")
	publishWork(t, env, created) // 影片長度 12500 毫秒

	got := call(t, env.srv, http.MethodPut, path, authorization, body)
	if got.status != http.StatusOK || got.body["description"] != "改過的描述" || got.body["coverTimeMs"] != float64(3000) {
		t.Fatalf("put: %d %v", got.status, got.body)
	}
	detail := call(t, env.srv, http.MethodGet, "/v1/works/"+id, authorization, "")
	tags, _ := detail.body["tags"].([]any)
	if detail.status != http.StatusOK || detail.body["coverTimeMs"] != float64(3000) || len(tags) != 1 ||
		tags[0].(map[string]any)["name"] != "層次剪" {
		t.Fatalf("get after put: %d %v", detail.status, detail.body)
	}

	wantProblem(t, call(t, env.srv, http.MethodPut, path, other, body), http.StatusNotFound, "WORK_NOT_FOUND")
	wantProblem(t, call(t, env.srv, http.MethodPut, path, authorization, `{"description":"","tags":["層次剪"],"coverTimeMs":12500}`),
		http.StatusUnprocessableEntity, "INVALID_COVER_TIME")
	wantProblem(t, call(t, env.srv, http.MethodPut, path, authorization, `{"description":"","tags":["層次剪"],"coverTimeMs":0,"serviceId":"not-a-uuid"}`),
		http.StatusNotFound, "SERVICE_NOT_FOUND")
}

func TestListMyWorksFilters(t *testing.T) {
	env := newEnv(t)
	authorization, _ := registerDesigner(t, env.srv, env.designers)
	created := createWork(t, env.srv, authorization, validWork)
	publishWork(t, env, created)
	id := workID(created)
	path := "/v1/me/works/" + id
	count := func(filter string) int {
		t.Helper()
		got := call(t, env.srv, http.MethodGet, "/v1/me/works?filter="+filter, authorization, "")
		if got.status != http.StatusOK {
			t.Fatalf("filter=%s: %d %v", filter, got.status, got.body)
		}
		return len(got.body["items"].([]any))
	}

	if err := env.db.RunInTx(context.Background(), func(ctx context.Context, tx bun.Tx) error {
		return env.works.Hide(ctx, tx, uuid.MustParse(id), "reason")
	}); err != nil {
		t.Fatal(err)
	}
	if got := count("hidden"); got != 1 {
		t.Fatalf("filter=hidden = %d, want 1", got)
	}
	if count("published") != 0 || count("unlisted") != 0 {
		t.Fatal("hidden work listed under published or unlisted")
	}
	if err := env.db.RunInTx(context.Background(), func(ctx context.Context, tx bun.Tx) error {
		return env.works.Unhide(ctx, tx, uuid.MustParse(id))
	}); err != nil {
		t.Fatal(err)
	}

	// 不合法的 filter 由 OpenAPI 驗證 middleware 擋下。
	invalid := call(t, env.srv, http.MethodGet, "/v1/me/works?filter=bogus", authorization, "")
	t.Logf("filter=bogus: %d %v", invalid.status, invalid.body)
	wantProblem(t, invalid, http.StatusBadRequest, "BAD_REQUEST")

	pinned := call(t, env.srv, http.MethodPatch, path, authorization, `{"pinned":true}`)
	unpinned := call(t, env.srv, http.MethodPatch, path, authorization, `{"pinned":false}`)
	if pinned.body["pinned"] != true || unpinned.status != http.StatusOK || unpinned.body["pinned"] != false {
		t.Fatalf("unpin: %d %v", unpinned.status, unpinned.body)
	}
	call(t, env.srv, http.MethodPatch, path, authorization, `{"unlisted":true}`)
	relisted := call(t, env.srv, http.MethodPatch, path, authorization, `{"unlisted":false}`)
	if relisted.status != http.StatusOK || relisted.body["unlisted"] != false || count("published") != 1 {
		t.Fatalf("relist: %d %v", relisted.status, relisted.body)
	}
}

func TestCreateMyWorkDraft(t *testing.T) {
	env := newEnv(t)
	authorization, _ := registerDesigner(t, env.srv, env.designers)

	got := createWork(t, env.srv, authorization, `{"tags":["挑染"],"coverTimeMs":0,"sizeBytes":1,"draft":true}`)
	if w := got.body["work"].(map[string]any); w["status"] != "draft" {
		t.Fatalf("status = %v, want draft", w["status"])
	}
	got = createWork(t, env.srv, authorization, `{"tags":["挑染"],"coverTimeMs":0,"sizeBytes":1,"draft":false}`)
	if w := got.body["work"].(map[string]any); w["status"] != "processing" {
		t.Fatalf("status = %v, want processing", w["status"])
	}
}

func TestPublishDraftThroughPatch(t *testing.T) {
	env := newEnv(t)
	authorization, _ := registerDesigner(t, env.srv, env.designers)
	created := createWork(t, env.srv, authorization, `{"tags":["挑染"],"coverTimeMs":0,"sizeBytes":1,"draft":true}`)
	path := "/v1/me/works/" + workID(created)

	before := call(t, env.srv, http.MethodGet, "/v1/me/works?filter=draft", authorization, "")
	if before.status != http.StatusOK || len(before.body["items"].([]any)) != 1 {
		t.Fatalf("filter=draft before publish: %d %v", before.status, before.body)
	}
	wantProblem(t, call(t, env.srv, http.MethodPatch, path, authorization, `{"draft":true}`), http.StatusUnprocessableEntity, "INVALID_DRAFT")
	got := call(t, env.srv, http.MethodPatch, path, authorization, `{"draft":false}`)
	if got.status != http.StatusOK || got.body["status"] != "processing" {
		t.Fatalf("publish draft: %d %v", got.status, got.body)
	}
	drafts := call(t, env.srv, http.MethodGet, "/v1/me/works?filter=draft", authorization, "")
	if drafts.status != http.StatusOK || len(drafts.body["items"].([]any)) != 0 {
		t.Fatalf("filter=draft after publish: %d %v", drafts.status, drafts.body)
	}
}
