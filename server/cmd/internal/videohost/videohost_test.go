package videohost_test

import (
	"strings"
	"testing"

	"github.com/yongde2900/morrow/server/cmd/internal/videohost"
	"github.com/yongde2900/morrow/server/internal/platform/cloudflare"
	"github.com/yongde2900/morrow/server/internal/platform/localvideo"
)

// setEnv 把 m 設成這個測試的環境變數，測完自動還原。
func setEnv(t *testing.T, m map[string]string) {
	t.Helper()
	for k, v := range m {
		t.Setenv(k, v)
	}
}

func cloudflareEnv() map[string]string {
	return map[string]string{
		"VIDEO_HOST":                      "cloudflare",
		"CLOUDFLARE_ACCOUNT_ID":           "acct",
		"CLOUDFLARE_STREAM_TOKEN":         "token",
		"CLOUDFLARE_STREAM_CUSTOMER_CODE": "code",
	}
}

func TestNewBuildsCloudflareStream(t *testing.T) {
	setEnv(t, cloudflareEnv())
	host, err := videohost.New()
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	if _, ok := host.(*cloudflare.Stream); !ok {
		t.Fatalf("New() = %T, want *cloudflare.Stream", host)
	}
}

func TestNewBuildsLocalHost(t *testing.T) {
	setEnv(t, map[string]string{"VIDEO_HOST": "local", "LOCAL_VIDEO_DIR": t.TempDir(), "LOCAL_VIDEO_BASE_URL": ""})
	host, err := videohost.New()
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	local, ok := host.(*localvideo.Host)
	if !ok {
		t.Fatalf("New() = %T, want *localvideo.Host", host)
	}
	if got, want := local.PlaybackURL("abc"), "http://localhost:8080/dev/video/abc.mp4"; got != want {
		t.Fatalf("PlaybackURL() = %q, want the default base URL %q", got, want)
	}
}

func TestNewRejectsMissingCloudflareSettings(t *testing.T) {
	for _, name := range []string{"CLOUDFLARE_ACCOUNT_ID", "CLOUDFLARE_STREAM_TOKEN", "CLOUDFLARE_STREAM_CUSTOMER_CODE"} {
		t.Run(name, func(t *testing.T) {
			env := cloudflareEnv()
			env[name] = ""
			setEnv(t, env)
			_, err := videohost.New()
			if err == nil || !strings.Contains(err.Error(), name) {
				t.Fatalf("New() error = %v, want it to mention %s", err, name)
			}
		})
	}
}

func TestNewRejectsUnsetOrUnknownHost(t *testing.T) {
	for _, host := range []string{"", "foo"} {
		t.Run("host="+host, func(t *testing.T) {
			t.Setenv("VIDEO_HOST", host)
			if _, err := videohost.New(); err == nil {
				t.Fatal("New() error = nil, want an error")
			}
		})
	}
}
