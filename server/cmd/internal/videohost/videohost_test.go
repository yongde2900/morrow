package videohost_test

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"strings"
	"sync"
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

// testSigningKeyPEM 產生一次測試用的 signing key，格式同 POST /stream/keys 回應的 pem（base64 編碼的 PEM）。
var testSigningKeyPEM = sync.OnceValue(func() string {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		panic(err)
	}
	block := &pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)}
	return base64.StdEncoding.EncodeToString(pem.EncodeToMemory(block))
})

func cloudflareEnv() map[string]string {
	return map[string]string{
		"VIDEO_HOST":                        "cloudflare",
		"CLOUDFLARE_ACCOUNT_ID":             "acct",
		"CLOUDFLARE_STREAM_TOKEN":           "token",
		"CLOUDFLARE_STREAM_CUSTOMER_CODE":   "code",
		"CLOUDFLARE_STREAM_SIGNING_KEY_ID":  "kid",
		"CLOUDFLARE_STREAM_SIGNING_KEY_PEM": testSigningKeyPEM(),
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
	for _, name := range []string{"CLOUDFLARE_ACCOUNT_ID", "CLOUDFLARE_STREAM_TOKEN", "CLOUDFLARE_STREAM_CUSTOMER_CODE", "CLOUDFLARE_STREAM_SIGNING_KEY_ID", "CLOUDFLARE_STREAM_SIGNING_KEY_PEM"} {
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

func TestNewRejectsBadSigningKey(t *testing.T) {
	env := cloudflareEnv()
	env["CLOUDFLARE_STREAM_SIGNING_KEY_PEM"] = "not-a-key"
	setEnv(t, env)
	if _, err := videohost.New(); err == nil || !strings.Contains(err.Error(), "CLOUDFLARE_STREAM_SIGNING_KEY_PEM") {
		t.Fatalf("New() error = %v, want it to name CLOUDFLARE_STREAM_SIGNING_KEY_PEM", err)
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
