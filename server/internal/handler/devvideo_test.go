package handler_test

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/yongde2900/morrow/server/internal/handler"
	"github.com/yongde2900/morrow/server/internal/platform/localvideo"
)

// 這些測試走完整的路由，確認 /dev/video/uploads/ 不受 1 MiB 本文上限限制，而且 DevVideo 收到完整路徑。
// 路由不碰資料庫，所以 Deps 留空。
func newDevVideoRouter(t *testing.T, dev http.Handler) *httptest.Server {
	t.Helper()
	router, err := handler.NewRouter(handler.Config{MinSupportedAppVersion: "1.0.0", LatestAppVersion: "1.0.0", DevVideo: dev}, handler.Deps{})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(router)
	t.Cleanup(srv.Close)
	return srv
}

func patch(t *testing.T, url string, body []byte) *http.Response {
	t.Helper()
	req, err := http.NewRequest(http.MethodPatch, url, bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Tus-Resumable", "1.0.0")
	req.Header.Set("Upload-Offset", "0")
	req.Header.Set("Content-Type", "application/offset+octet-stream")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { res.Body.Close() })
	return res
}

func TestDevVideoReceivesTheFullPathAndALargeBody(t *testing.T) {
	var gotPath string
	var gotBytes int64
	srv := newDevVideoRouter(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotBytes, _ = io.Copy(io.Discard, r.Body)
		w.WriteHeader(http.StatusNoContent)
	}))

	body := make([]byte, 2<<20)
	res := patch(t, srv.URL+"/dev/video/uploads/abc", body)

	if res.StatusCode != http.StatusNoContent {
		t.Fatalf("status = %d, want 204", res.StatusCode)
	}
	if gotPath != "/dev/video/uploads/abc" {
		t.Fatalf("DevVideo path = %q, want the full path", gotPath)
	}
	if gotBytes != int64(len(body)) {
		t.Fatalf("DevVideo read %d bytes, want %d", gotBytes, len(body))
	}
}

// recordTransport 把 localvideo 送出的 webhook 記下來，不真的連線。
type recordTransport struct{ requests chan *http.Request }

func (rt recordTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	rt.requests <- r
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(bytes.NewReader(nil)), Request: r}, nil
}

func TestLocalVideoAcceptsATusPatchLargerThanTheBodyLimit(t *testing.T) {
	requests := make(chan *http.Request, 1)
	host, err := localvideo.New(localvideo.Config{
		Dir:           t.TempDir(),
		BaseURL:       "http://localvideo.test",
		WebhookSecret: "whsec-test",
		HTTPClient:    &http.Client{Transport: recordTransport{requests}},
	})
	if err != nil {
		t.Fatal(err)
	}
	srv := newDevVideoRouter(t, host.Handler())
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		host.Run(ctx)
		close(done)
	}()
	t.Cleanup(func() {
		cancel()
		<-done
	})

	size := 2 << 20
	_, uploadURL, err := host.CreateUpload(ctx, int64(size), 120*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	// CreateUpload 回傳的網址指向 BaseURL；測試伺服器的埠不固定，所以只取路徑。
	path := uploadURL[len("http://localvideo.test"):]
	res := patch(t, srv.URL+path, make([]byte, size))

	if res.StatusCode != http.StatusNoContent {
		t.Fatalf("PATCH status = %d, want 204", res.StatusCode)
	}
	if got := res.Header.Get("Upload-Offset"); got != strconv.Itoa(size) {
		t.Fatalf("Upload-Offset = %q, want %d", got, size)
	}
	select {
	case r := <-requests:
		if r.URL.String() != "http://localvideo.test/webhooks/video" {
			t.Fatalf("webhook URL = %s", r.URL)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("no webhook after the upload completed")
	}
}
