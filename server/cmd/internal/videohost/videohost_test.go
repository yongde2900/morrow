package videohost_test

import (
	"strings"
	"testing"

	"github.com/yongde2900/morrow/server/cmd/internal/videohost"
	"github.com/yongde2900/morrow/server/internal/platform/cloudflare"
)

func envOf(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func cloudflareEnv() map[string]string {
	return map[string]string{
		"VIDEO_HOST":                       "cloudflare",
		"CLOUDFLARE_ACCOUNT_ID":            "acct",
		"CLOUDFLARE_STREAM_TOKEN":          "token",
		"CLOUDFLARE_STREAM_CUSTOMER_CODE":  "code",
		"CLOUDFLARE_STREAM_WEBHOOK_SECRET": "secret",
	}
}

func TestNewBuildsCloudflareStream(t *testing.T) {
	host, err := videohost.New(envOf(cloudflareEnv()))
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	if _, ok := host.(*cloudflare.Stream); !ok {
		t.Fatalf("New() = %T, want *cloudflare.Stream", host)
	}
}

func TestNewRejectsMissingCloudflareSettings(t *testing.T) {
	for _, name := range []string{"CLOUDFLARE_ACCOUNT_ID", "CLOUDFLARE_STREAM_TOKEN", "CLOUDFLARE_STREAM_CUSTOMER_CODE", "CLOUDFLARE_STREAM_WEBHOOK_SECRET"} {
		t.Run(name, func(t *testing.T) {
			env := cloudflareEnv()
			delete(env, name)
			_, err := videohost.New(envOf(env))
			if err == nil || !strings.Contains(err.Error(), name) {
				t.Fatalf("New() error = %v, want it to mention %s", err, name)
			}
		})
	}
}

func TestNewRejectsUnsetOrUnknownHost(t *testing.T) {
	for _, host := range []string{"", "foo"} {
		t.Run("host="+host, func(t *testing.T) {
			if _, err := videohost.New(envOf(map[string]string{"VIDEO_HOST": host})); err == nil {
				t.Fatal("New() error = nil, want an error")
			}
		})
	}
}
