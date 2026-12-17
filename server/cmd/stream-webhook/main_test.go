package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type fakeSetter struct {
	gotURL string
	secret string
	err    error
}

func (f *fakeSetter) SetWebhook(_ context.Context, url string) (string, error) {
	f.gotURL = url
	return f.secret, f.err
}

func writeEnv(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), ".env")
	if content != "" {
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return path
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestRunSetsWebhookAndReplacesSecret(t *testing.T) {
	path := writeEnv(t, "A=1\nCLOUDFLARE_STREAM_WEBHOOK_SECRET=old\nB=2\n")
	setter := &fakeSetter{secret: "newsecret"}
	var out bytes.Buffer

	if err := run(context.Background(), []string{"https://x.trycloudflare.com"}, setter, path, &out); err != nil {
		t.Fatal(err)
	}
	if setter.gotURL != "https://x.trycloudflare.com/webhooks/video" {
		t.Errorf("url = %q", setter.gotURL)
	}
	if got, want := readFile(t, path), "A=1\nCLOUDFLARE_STREAM_WEBHOOK_SECRET=newsecret\nB=2\n"; got != want {
		t.Errorf(".env = %q, want %q", got, want)
	}
	if strings.Contains(out.String(), "newsecret") {
		t.Errorf("output leaks the secret: %q", out.String())
	}
	if !strings.Contains(out.String(), "重啟") {
		t.Errorf("output = %q, want a restart reminder", out.String())
	}
}

func TestRunAppendsSecretWhenMissing(t *testing.T) {
	for name, initial := range map[string]string{
		"trailing newline": "A=1\n",
		"no newline":       "A=1",
		"no file":          "",
	} {
		t.Run(name, func(t *testing.T) {
			path := writeEnv(t, initial)
			if err := run(context.Background(), []string{"https://x.example"}, &fakeSetter{secret: "s"}, path, &bytes.Buffer{}); err != nil {
				t.Fatal(err)
			}
			want := "A=1\nCLOUDFLARE_STREAM_WEBHOOK_SECRET=s\n"
			if initial == "" {
				want = "CLOUDFLARE_STREAM_WEBHOOK_SECRET=s\n"
			}
			if got := readFile(t, path); got != want {
				t.Errorf(".env = %q, want %q", got, want)
			}
		})
	}
}

func TestRunLeavesEnvUnchangedWhenSetterFails(t *testing.T) {
	initial := "A=1\nCLOUDFLARE_STREAM_WEBHOOK_SECRET=old\n"
	path := writeEnv(t, initial)
	wantErr := errors.New("cloudflare says no")

	err := run(context.Background(), []string{"https://x.example"}, &fakeSetter{err: wantErr}, path, &bytes.Buffer{})
	if !errors.Is(err, wantErr) {
		t.Errorf("err = %v, want %v", err, wantErr)
	}
	if got := readFile(t, path); got != initial {
		t.Errorf(".env = %q, want it unchanged", got)
	}
}

func TestRunUsageErrors(t *testing.T) {
	for name, args := range map[string][]string{
		"no args":    nil,
		"http url":   {"http://x.example"},
		"not a url":  {"x.example"},
		"extra args": {"https://x.example", "y"},
	} {
		t.Run(name, func(t *testing.T) {
			setter := &fakeSetter{secret: "s"}
			err := run(context.Background(), args, setter, writeEnv(t, ""), &bytes.Buffer{})
			if err == nil || !strings.Contains(err.Error(), "用法") {
				t.Errorf("err = %v, want a usage error", err)
			}
			if setter.gotURL != "" {
				t.Errorf("setter was called with %q", setter.gotURL)
			}
		})
	}
}

func TestRunKeepsFileModeAndLeavesNoTempFile(t *testing.T) {
	path := writeEnv(t, "A=1\n")
	if err := os.Chmod(path, 0o640); err != nil {
		t.Fatal(err)
	}
	if err := run(context.Background(), []string{"https://x.example"}, &fakeSetter{secret: "s"}, path, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o640 {
		t.Errorf("mode = %v, want 0640", info.Mode().Perm())
	}
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Errorf("dir has %d entries, want only .env", len(entries))
	}
}
