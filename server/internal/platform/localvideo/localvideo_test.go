package localvideo_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/yongde2900/morrow/server/internal/platform/cloudflare"
	"github.com/yongde2900/morrow/server/internal/platform/localvideo"
)

const (
	secret      = "whsec-local"
	maxDuration = 120 * time.Second
)

// newHost 建立 Host，並把它掛在 httptest 伺服器上；webhook 會送到同一個伺服器的 /webhooks/video。
// 收到的 webhook 事件放進回傳的 channel。
func newHost(t *testing.T) (*localvideo.Host, *httptest.Server, <-chan cloudflare.Event) {
	t.Helper()
	events := make(chan cloudflare.Event, 8)
	mux := http.NewServeMux()
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	host, err := localvideo.New(localvideo.Config{Dir: t.TempDir(), BaseURL: srv.URL, WebhookSecret: secret})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	mux.Handle("/dev/video/", host.Handler())
	mux.HandleFunc("/webhooks/video", func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		ev, err := cloudflare.ParseWebhook([]byte(r.Header.Get("Webhook-Signature")), body, secret, time.Now())
		if err != nil {
			t.Errorf("ParseWebhook() error = %v", err)
			http.Error(w, err.Error(), http.StatusUnauthorized)
			return
		}
		events <- ev
	})
	return host, srv, events
}

func run(t *testing.T, host *localvideo.Host) {
	t.Helper()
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
}

func tusRequest(t *testing.T, method, url string, body []byte, header map[string]string) *http.Response {
	t.Helper()
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequest(method, url, reader)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Tus-Resumable", "1.0.0")
	for k, v := range header {
		req.Header.Set(k, v)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { res.Body.Close() })
	return res
}

func upload(t *testing.T, url string, data []byte) {
	t.Helper()
	res := tusRequest(t, http.MethodPatch, url, data, map[string]string{
		"Upload-Offset": "0",
		"Content-Type":  "application/offset+octet-stream",
	})
	if res.StatusCode != http.StatusNoContent {
		body, _ := io.ReadAll(res.Body)
		t.Fatalf("PATCH %s = %d %s, want 204", url, res.StatusCode, body)
	}
}

func waitEvent(t *testing.T, events <-chan cloudflare.Event) cloudflare.Event {
	t.Helper()
	select {
	case ev := <-events:
		return ev
	case <-time.After(30 * time.Second):
		t.Fatal("timed out waiting for the webhook")
		return cloudflare.Event{}
	}
}

func TestCreateUploadReturnsATusURL(t *testing.T) {
	host, srv, _ := newHost(t)

	id, url, err := host.CreateUpload(context.Background(), 1234, maxDuration)
	if err != nil {
		t.Fatalf("CreateUpload() error = %v", err)
	}
	if want := srv.URL + "/dev/video/uploads/" + id; url != want {
		t.Fatalf("uploadURL = %q, want %q", url, want)
	}

	res := tusRequest(t, http.MethodHead, url, nil, nil)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("HEAD status = %d, want 200", res.StatusCode)
	}
	if got := res.Header.Get("Upload-Length"); got != "1234" {
		t.Fatalf("Upload-Length = %q, want 1234", got)
	}
	if got := res.Header.Get("Upload-Offset"); got != "0" {
		t.Fatalf("Upload-Offset = %q, want 0", got)
	}
}

func TestStatusOfAnUnfinishedUpload(t *testing.T) {
	host, _, _ := newHost(t)
	id, _, err := host.CreateUpload(context.Background(), 1234, maxDuration)
	if err != nil {
		t.Fatal(err)
	}

	ev, err := host.Status(context.Background(), id)
	if err != nil {
		t.Fatalf("Status() error = %v", err)
	}
	if ev.Ready || ev.Failed {
		t.Fatalf("Status() = %+v, want neither Ready nor Failed", ev)
	}
}

func TestStatusOfAnUnknownVideo(t *testing.T) {
	host, _, _ := newHost(t)
	for _, id := range []string{"0123456789abcdef0123456789abcdef", "../escape"} {
		if _, err := host.Status(context.Background(), id); !errors.Is(err, cloudflare.ErrVideoNotFound) {
			t.Fatalf("Status(%q) error = %v, want ErrVideoNotFound", id, err)
		}
	}
}

func TestSetPublicIsWrittenToTheStateFile(t *testing.T) {
	dir := t.TempDir()
	host, err := localvideo.New(localvideo.Config{Dir: dir, BaseURL: "http://x", WebhookSecret: secret})
	if err != nil {
		t.Fatal(err)
	}
	id, _, err := host.CreateUpload(context.Background(), 10, maxDuration)
	if err != nil {
		t.Fatal(err)
	}

	if err := host.SetPublic(context.Background(), id, true); err != nil {
		t.Fatalf("SetPublic() error = %v", err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, id+".json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"public":true`) {
		t.Fatalf("state file = %s, want public true", raw)
	}

	if err := host.SetPublic(context.Background(), "ffffffffffffffffffffffffffffffff", true); !errors.Is(err, cloudflare.ErrVideoNotFound) {
		t.Fatalf("SetPublic(unknown) error = %v, want ErrVideoNotFound", err)
	}
}

func TestDeleteRemovesTheFilesAndIsIdempotent(t *testing.T) {
	dir := t.TempDir()
	host, err := localvideo.New(localvideo.Config{Dir: dir, BaseURL: "http://x", WebhookSecret: secret})
	if err != nil {
		t.Fatal(err)
	}
	id, _, err := host.CreateUpload(context.Background(), 10, maxDuration)
	if err != nil {
		t.Fatal(err)
	}
	if err := host.SetPublic(context.Background(), id, true); err != nil {
		t.Fatal(err)
	}

	if err := host.Delete(context.Background(), id); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("files left after Delete: %v", entries)
	}
	if err := host.Delete(context.Background(), id); err != nil {
		t.Fatalf("second Delete() error = %v, want nil", err)
	}
	if _, err := host.Status(context.Background(), id); !errors.Is(err, cloudflare.ErrVideoNotFound) {
		t.Fatalf("Status() after Delete error = %v, want ErrVideoNotFound", err)
	}
}

func TestURLFormats(t *testing.T) {
	host, err := localvideo.New(localvideo.Config{Dir: t.TempDir(), BaseURL: "http://localhost:8080", WebhookSecret: secret})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := host.PlaybackURL("abc"), "http://localhost:8080/dev/video/abc.mp4"; got != want {
		t.Fatalf("PlaybackURL() = %q, want %q", got, want)
	}
	if got, want := host.ThumbnailURL("abc", 1500*time.Millisecond), "http://localhost:8080/dev/video/abc/thumbnail.jpg?time=1.5s"; got != want {
		t.Fatalf("ThumbnailURL() = %q, want %q", got, want)
	}
}

func TestNewRequiresDirAndBaseURL(t *testing.T) {
	for name, cfg := range map[string]localvideo.Config{
		"dir":  {BaseURL: "http://x"},
		"base": {Dir: t.TempDir()},
	} {
		if _, err := localvideo.New(cfg); err == nil {
			t.Errorf("New() without %s: error = nil", name)
		}
	}
}

// makeVideo 用 ffmpeg 產生 seconds 秒、360x640 的直式 mp4。
func makeVideo(t *testing.T, seconds float64) []byte {
	t.Helper()
	for _, bin := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(bin); err != nil {
			t.Skipf("%s not installed", bin)
		}
	}
	path := filepath.Join(t.TempDir(), "in.mp4")
	cmd := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i",
		"testsrc=size=360x640:rate=10:duration="+strconv.FormatFloat(seconds, 'f', -1, 64),
		"-pix_fmt", "yuv420p", "-y", path)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("ffmpeg: %v\n%s", err, out)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestUploadedVideoBecomesReady(t *testing.T) {
	data := makeVideo(t, 2)
	host, _, events := newHost(t)
	run(t, host)
	id, url, err := host.CreateUpload(context.Background(), int64(len(data)), maxDuration)
	if err != nil {
		t.Fatal(err)
	}

	upload(t, url, data)

	ev := waitEvent(t, events)
	if ev.VideoID != id || !ev.Ready || ev.Failed || ev.Width != 360 || ev.Height != 640 {
		t.Fatalf("webhook event = %+v, want ready 360x640 for %s", ev, id)
	}
	if ev.Duration < 1900*time.Millisecond || ev.Duration > 2200*time.Millisecond {
		t.Fatalf("webhook duration = %v, want about 2s", ev.Duration)
	}
	status, err := host.Status(context.Background(), id)
	if err != nil {
		t.Fatalf("Status() error = %v", err)
	}
	if status != ev {
		t.Fatalf("Status() = %+v, want the webhook event %+v", status, ev)
	}

	// 原檔
	res, err := http.Get(host.PlaybackURL(id))
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	got, _ := io.ReadAll(res.Body)
	if res.StatusCode != http.StatusOK || res.Header.Get("Content-Type") != "video/mp4" || !bytes.Equal(got, data) {
		t.Fatalf("playback = %d %s (%d bytes), want the original %d bytes as video/mp4",
			res.StatusCode, res.Header.Get("Content-Type"), len(got), len(data))
	}

	// 縮圖：第二次從快取
	thumbURL := host.ThumbnailURL(id, 1500*time.Millisecond)
	first := fetchThumbnail(t, thumbURL)
	t.Setenv("PATH", t.TempDir()) // 第二次若還要跑 ffmpeg 就會失敗
	second := fetchThumbnail(t, thumbURL)
	if !bytes.Equal(first, second) {
		t.Fatal("second thumbnail differs from the cached one")
	}
}

func fetchThumbnail(t *testing.T, url string) []byte {
	t.Helper()
	res, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)
	if res.StatusCode != http.StatusOK || res.Header.Get("Content-Type") != "image/jpeg" || len(body) == 0 {
		t.Fatalf("GET %s = %d %s (%d bytes), want a jpeg", url, res.StatusCode, res.Header.Get("Content-Type"), len(body))
	}
	return body
}

func TestTooLongVideoFails(t *testing.T) {
	data := makeVideo(t, 130)
	host, _, events := newHost(t)
	run(t, host)
	id, url, err := host.CreateUpload(context.Background(), int64(len(data)), maxDuration)
	if err != nil {
		t.Fatal(err)
	}

	upload(t, url, data)

	ev := waitEvent(t, events)
	if ev.VideoID != id || !ev.Failed || ev.Ready {
		t.Fatalf("webhook event = %+v, want failed", ev)
	}
	if status, _ := host.Status(context.Background(), id); !status.Failed {
		t.Fatalf("Status() = %+v, want failed", status)
	}
}

func TestNotAVideoFails(t *testing.T) {
	if _, err := exec.LookPath("ffprobe"); err != nil {
		t.Skip("ffprobe not installed")
	}
	host, _, events := newHost(t)
	run(t, host)
	data := []byte(strings.Repeat("not a video ", 100))
	id, url, err := host.CreateUpload(context.Background(), int64(len(data)), maxDuration)
	if err != nil {
		t.Fatal(err)
	}

	upload(t, url, data)

	ev := waitEvent(t, events)
	if ev.VideoID != id || !ev.Failed || ev.Ready {
		t.Fatalf("webhook event = %+v, want failed", ev)
	}
}

func TestVideoSlightlyOverTheLimitIsAccepted(t *testing.T) {
	data := makeVideo(t, 120.3)
	host, _, events := newHost(t)
	run(t, host)
	id, url, err := host.CreateUpload(context.Background(), int64(len(data)), maxDuration)
	if err != nil {
		t.Fatal(err)
	}

	upload(t, url, data)

	ev := waitEvent(t, events)
	if ev.VideoID != id || !ev.Ready || ev.Failed {
		t.Fatalf("webhook event = %+v, want ready (120.3s is within the tolerance)", ev)
	}
}

func TestUploadCompletesWithoutAWebhookSecret(t *testing.T) {
	data := makeVideo(t, 2)
	mux := http.NewServeMux()
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	host, err := localvideo.New(localvideo.Config{Dir: t.TempDir(), BaseURL: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	mux.Handle("/dev/video/", host.Handler())
	run(t, host)
	id, url, err := host.CreateUpload(context.Background(), int64(len(data)), maxDuration)
	if err != nil {
		t.Fatal(err)
	}

	upload(t, url, data) // 沒有人讀完成通知的話，這裡會卡住

	deadline := time.Now().Add(10 * time.Second)
	for {
		ev, err := host.Status(context.Background(), id)
		if err != nil {
			t.Fatal(err)
		}
		if ev.Ready {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("Status() = %+v, want Ready", ev)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func TestThumbnailRejectsAnInvalidTime(t *testing.T) {
	_, srv, _ := newHost(t)
	for _, q := range []string{"NaN", "NaNs", "Inf", "+Inf", "-Inf", "-1s", "abc", ""} {
		res, err := http.Get(srv.URL + "/dev/video/abc/thumbnail.jpg?time=" + q)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != http.StatusBadRequest {
			t.Errorf("time=%q status = %d, want 400", q, res.StatusCode)
		}
	}
}

// 本機不檢查簽章，簽章網址就是一般網址。
func TestSignedURLsAreThePlainURLs(t *testing.T) {
	h, _, _ := newHost(t)
	exp := time.Now().Add(time.Hour)
	if got, want := h.SignedPlaybackURL("abc", exp), h.PlaybackURL("abc"); got != want {
		t.Errorf("SignedPlaybackURL() = %q, want %q", got, want)
	}
	if got, want := h.SignedThumbnailURL("abc", 2*time.Second, exp), h.ThumbnailURL("abc", 2*time.Second); got != want {
		t.Errorf("SignedThumbnailURL() = %q, want %q", got, want)
	}
}
