package handler_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/yongde2900/morrow/server/internal/platform/cloudflare"
)

func postWebhook(t *testing.T, env *testEnv, body, signature string) response {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, env.srv.URL+"/webhooks/video", bytes.NewBufferString(body))
	if err != nil {
		t.Fatal(err)
	}
	if signature != "" {
		req.Header.Set("Webhook-Signature", signature)
	}
	res, err := env.srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	out := response{status: res.StatusCode, contentType: res.Header.Get("Content-Type")}
	if raw, _ := io.ReadAll(res.Body); len(bytes.TrimSpace(raw)) > 0 {
		if err := json.Unmarshal(raw, &out.body); err != nil {
			t.Fatalf("webhook: invalid JSON %q: %v", raw, err)
		}
	}
	return out
}

func readyWebhook(videoID string) string {
	return `{"uid":"` + videoID + `","readyToStream":true,"duration":12.5,"input":{"width":1080,"height":1920},"status":{"state":"ready"}}`
}

func TestVideoWebhookAdvancesTheWork(t *testing.T) {
	env := newEnv(t)
	authorization, _ := registerDesigner(t, env.srv, env.designers)
	created := createWork(t, env.srv, authorization, validWork)
	id := workID(created)
	videoID := videoIDOf(t, env, uuid.MustParse(id))

	body := readyWebhook(videoID)
	got := postWebhook(t, env, body, cloudflare.SignWebhook([]byte(body), webhookSecret, time.Now()))

	if got.status != http.StatusOK {
		t.Fatalf("webhook: %d %v", got.status, got.body)
	}
	// 發布要等 River 執行審核工作；這裡只確認 webhook 已經填入長度。
	mine := call(t, env.srv, http.MethodGet, "/v1/me/works", authorization, "")
	item := mine.body["items"].([]any)[0].(map[string]any)
	if item["id"] != id || item["durationMs"] != float64(12500) {
		t.Fatalf("my works = %v, want durationMs 12500", mine.body)
	}
}

func TestVideoWebhookRejectsBadSignatures(t *testing.T) {
	env := newEnv(t)
	body := readyWebhook("video-1")
	valid := cloudflare.SignWebhook([]byte(body), webhookSecret, time.Now())

	for name, signature := range map[string]string{
		"missing":      "",
		"wrong secret": cloudflare.SignWebhook([]byte(body), "other-secret", time.Now()),
		"stale":        cloudflare.SignWebhook([]byte(body), webhookSecret, time.Now().Add(-time.Hour)),
		"other body":   cloudflare.SignWebhook([]byte(body+" "), webhookSecret, time.Now()),
	} {
		t.Run(name, func(t *testing.T) {
			wantProblem(t, postWebhook(t, env, body, signature), http.StatusUnauthorized, "INVALID_SIGNATURE")
		})
	}
	if got := postWebhook(t, env, body, valid); got.status != http.StatusOK {
		t.Fatalf("valid signature: %d %v", got.status, got.body)
	}
}

func TestVideoWebhookRejectsUnparsableBody(t *testing.T) {
	env := newEnv(t)
	body := `{"uid":`

	got := postWebhook(t, env, body, cloudflare.SignWebhook([]byte(body), webhookSecret, time.Now()))

	wantProblem(t, got, http.StatusBadRequest, "BAD_REQUEST")
}

func TestVideoWebhookBodyIsLimited(t *testing.T) {
	env := newEnv(t)
	body := strings.Repeat("a", 2<<20)

	got := postWebhook(t, env, body, cloudflare.SignWebhook([]byte(body), webhookSecret, time.Now()))

	wantProblem(t, got, http.StatusRequestEntityTooLarge, "PAYLOAD_TOO_LARGE")
}
