package cloudflare

import (
	"context"
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func newTestStream(t *testing.T, h http.HandlerFunc) *Stream {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return NewStream(StreamConfig{AccountID: "acc", Token: "tok", CustomerCode: "cc", APIBase: srv.URL}, srv.Client())
}

func TestCreateUpload(t *testing.T) {
	s := newTestStream(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/accounts/acc/stream" || r.URL.RawQuery != "direct_user=true" {
			t.Errorf("request = %s %s", r.Method, r.URL)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer tok" {
			t.Errorf("Authorization = %q", got)
		}
		if got := r.Header.Get("Tus-Resumable"); got != "1.0.0" {
			t.Errorf("Tus-Resumable = %q", got)
		}
		if got := r.Header.Get("Upload-Length"); got != "5000000" {
			t.Errorf("Upload-Length = %q", got)
		}
		meta := map[string]string{}
		for _, kv := range strings.Split(r.Header.Get("Upload-Metadata"), ",") {
			k, v, _ := strings.Cut(kv, " ")
			dec, err := base64.StdEncoding.DecodeString(v)
			if err != nil {
				t.Errorf("metadata %q: %v", kv, err)
			}
			meta[k] = string(dec)
		}
		if meta["maxDurationSeconds"] != "120" {
			t.Errorf("maxDurationSeconds = %q", meta["maxDurationSeconds"])
		}
		if _, ok := meta["requiresignedurls"]; !ok {
			t.Error("requiresignedurls missing")
		}
		expiry, err := time.Parse(time.RFC3339, meta["expiry"])
		if err != nil {
			t.Errorf("expiry %q: %v", meta["expiry"], err)
		}
		if d := time.Until(expiry); d < 5*time.Hour+55*time.Minute || d > 6*time.Hour+time.Minute {
			t.Errorf("expiry in %v, want about 6h", d)
		}
		w.Header().Set("Location", "https://upload.example/tus/abc")
		w.Header().Set("stream-media-id", "v1")
		w.WriteHeader(http.StatusCreated)
	})

	id, uploadURL, err := s.CreateUpload(context.Background(), 5_000_000, 120*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if id != "v1" || uploadURL != "https://upload.example/tus/abc" {
		t.Errorf("got %q, %q", id, uploadURL)
	}
}

func TestCreateUploadErrors(t *testing.T) {
	s := newTestStream(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		io.WriteString(w, `{"success":false,"errors":[{"code":1001,"message":"bad length"}]}`)
	})
	_, _, err := s.CreateUpload(context.Background(), 1, time.Second)
	if err == nil || !strings.Contains(err.Error(), "bad length") {
		t.Fatalf("err = %v, want the Cloudflare error message", err)
	}

	s = newTestStream(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusCreated) })
	if _, _, err := s.CreateUpload(context.Background(), 1, time.Second); err == nil {
		t.Fatal("want an error when the response has no Location")
	}
}

func TestSetPublic(t *testing.T) {
	for _, tc := range []struct {
		public bool
		body   string
	}{{true, `{"requireSignedURLs":false}`}, {false, `{"requireSignedURLs":true}`}} {
		s := newTestStream(t, func(w http.ResponseWriter, r *http.Request) {
			body, _ := io.ReadAll(r.Body)
			if r.Method != http.MethodPost || r.URL.Path != "/accounts/acc/stream/v1" || string(body) != tc.body {
				t.Errorf("request = %s %s %s", r.Method, r.URL.Path, body)
			}
			if got := r.Header.Get("Authorization"); got != "Bearer tok" {
				t.Errorf("Authorization = %q", got)
			}
			io.WriteString(w, `{"success":true,"result":{}}`)
		})
		if err := s.SetPublic(context.Background(), "v1", tc.public); err != nil {
			t.Errorf("SetPublic(%v): %v", tc.public, err)
		}
	}
}

func TestDelete(t *testing.T) {
	for _, tc := range []struct {
		status  int
		wantErr bool
	}{{http.StatusOK, false}, {http.StatusNotFound, false}, {http.StatusInternalServerError, true}} {
		s := newTestStream(t, func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodDelete || r.URL.Path != "/accounts/acc/stream/v1" {
				t.Errorf("request = %s %s", r.Method, r.URL.Path)
			}
			w.WriteHeader(tc.status)
		})
		if err := s.Delete(context.Background(), "v1"); (err != nil) != tc.wantErr {
			t.Errorf("status %d: err = %v, wantErr %v", tc.status, err, tc.wantErr)
		}
	}
}

func TestStatus(t *testing.T) {
	for _, tc := range []struct {
		name    string
		status  int
		body    string
		want    Event
		wantErr error
	}{
		{
			name:   "ready",
			status: 200,
			body:   `{"success":true,"result":{"uid":"v1","readyToStream":true,"status":{"state":"ready"},"duration":12.5,"input":{"width":1080,"height":1920}}}`,
			want:   Event{VideoID: "v1", Ready: true, Duration: 12500 * time.Millisecond, Width: 1080, Height: 1920},
		},
		{
			name:   "error",
			status: 200,
			body:   `{"success":true,"result":{"uid":"v1","readyToStream":false,"status":{"state":"error","errorReasonCode":"ERR_MALFORMED_VIDEO"}}}`,
			want:   Event{VideoID: "v1", Failed: true},
		},
		{
			name:   "in progress",
			status: 200,
			body:   `{"success":true,"result":{"uid":"v1","readyToStream":false,"status":{"state":"inprogress"}}}`,
			want:   Event{VideoID: "v1"},
		},
		{name: "not found", status: 404, body: `{"success":false,"errors":[{"code":10003,"message":"not found"}]}`, wantErr: ErrVideoNotFound},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newTestStream(t, func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet || r.URL.Path != "/accounts/acc/stream/v1" {
					t.Errorf("request = %s %s", r.Method, r.URL.Path)
				}
				w.WriteHeader(tc.status)
				io.WriteString(w, tc.body)
			})
			got, err := s.Status(context.Background(), "v1")
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("err = %v, want %v", err, tc.wantErr)
			}
			if got != tc.want {
				t.Errorf("got %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestURLs(t *testing.T) {
	s := NewStream(StreamConfig{AccountID: "acc", Token: "tok", CustomerCode: "cc"}, http.DefaultClient)
	if got, want := s.PlaybackURL("v1"), "https://customer-cc.cloudflarestream.com/v1/manifest/video.m3u8"; got != want {
		t.Errorf("PlaybackURL = %q, want %q", got, want)
	}
	if got, want := s.ThumbnailURL("v1", 1500*time.Millisecond), "https://customer-cc.cloudflarestream.com/v1/thumbnails/thumbnail.jpg?time=1.5s"; got != want {
		t.Errorf("ThumbnailURL = %q, want %q", got, want)
	}
}

func TestSetWebhook(t *testing.T) {
	s := newTestStream(t, func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if r.Method != http.MethodPut || r.URL.Path != "/accounts/acc/stream/webhook" || string(body) != `{"notificationUrl":"https://x.example/webhooks/video"}` {
			t.Errorf("request = %s %s %s", r.Method, r.URL.Path, body)
		}
		io.WriteString(w, `{"success":true,"errors":[],"result":{"notificationUrl":"https://x.example/webhooks/video","secret":"s3cret"}}`)
	})
	secret, err := s.SetWebhook(context.Background(), "https://x.example/webhooks/video")
	if err != nil {
		t.Fatal(err)
	}
	if secret != "s3cret" {
		t.Errorf("secret = %q", secret)
	}
}

func TestSetWebhookError(t *testing.T) {
	s := newTestStream(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		io.WriteString(w, `{"success":false,"errors":[{"code":10005,"message":"invalid url"}]}`)
	})
	if _, err := s.SetWebhook(context.Background(), "x"); err == nil || !strings.Contains(err.Error(), "invalid url") {
		t.Fatalf("err = %v, want the Cloudflare error message", err)
	}
}
