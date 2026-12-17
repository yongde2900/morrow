// stream-webhook 把 Cloudflare Stream 的 webhook 指向指定的公開網址，並把新的 secret 寫進 .env；開發用。
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/yongde2900/morrow/server/internal/platform/cloudflare"
)

const (
	usage     = "用法：stream-webhook https://<公開網址>"
	secretKey = "CLOUDFLARE_STREAM_WEBHOOK_SECRET"
	// envPath 是根目錄的 .env；make 從 server/ 執行。
	envPath = "../.env"
)

// webhookSetter 是 cloudflare.Stream 的 SetWebhook，測試時換成 fake。
type webhookSetter interface {
	SetWebhook(ctx context.Context, notificationURL string) (string, error)
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := connectAndRun(ctx, os.Args[1:])
	stop()
	if err != nil {
		fmt.Fprintln(os.Stderr, "stream-webhook:", err)
		os.Exit(1)
	}
}

func connectAndRun(ctx context.Context, args []string) error {
	accountID, token := os.Getenv("CLOUDFLARE_ACCOUNT_ID"), os.Getenv("CLOUDFLARE_STREAM_TOKEN")
	if accountID == "" || token == "" {
		return errors.New("CLOUDFLARE_ACCOUNT_ID 和 CLOUDFLARE_STREAM_TOKEN 都要設定（寫在根目錄 .env，用 make stream-webhook 執行會自動帶入）")
	}
	stream := cloudflare.NewStream(cloudflare.StreamConfig{AccountID: accountID, Token: token}, &http.Client{Timeout: 30 * time.Second})
	return run(ctx, args, stream, envPath, os.Stdout)
}

// run 設定 webhook，成功後把新的 secret 寫進 envPath；失敗時 envPath 不變。
func run(ctx context.Context, args []string, setter webhookSetter, envPath string, out io.Writer) error {
	if len(args) != 1 || !strings.HasPrefix(args[0], "https://") {
		return errors.New(usage)
	}
	notificationURL := strings.TrimRight(args[0], "/") + "/webhooks/video"

	secret, err := setter.SetWebhook(ctx, notificationURL)
	if err != nil {
		return err
	}
	if err := writeSecret(envPath, secret); err != nil {
		return fmt.Errorf("webhook 已設定，但 %s 寫入失敗（舊的 secret 已失效，請重新執行）：%w", envPath, err)
	}
	fmt.Fprintf(out, "webhook 已指向 %s，新的 secret 已寫進 %s。請重啟 make api 和 make worker。\n", notificationURL, envPath)
	return nil
}

// writeSecret 把 secretKey 那一行換成新值，沒有就加在最後，其他行不動。
func writeSecret(path, secret string) error {
	mode := os.FileMode(0o600)
	data, err := os.ReadFile(path)
	switch {
	case err == nil:
		if info, statErr := os.Stat(path); statErr == nil {
			mode = info.Mode().Perm()
		}
	case !errors.Is(err, os.ErrNotExist):
		return err
	}

	line := secretKey + "=" + secret
	lines := strings.Split(string(data), "\n")
	replaced := false
	for i, l := range lines {
		if strings.HasPrefix(l, secretKey+"=") {
			lines[i], replaced = line, true
		}
	}
	content := strings.Join(lines, "\n")
	if !replaced {
		if content != "" && !strings.HasSuffix(content, "\n") {
			content += "\n"
		}
		content += line + "\n"
	}
	return replaceFile(path, []byte(content), mode)
}

// replaceFile 先寫同目錄的暫存檔再 rename，寫到一半失敗時原檔不會被截斷。
func replaceFile(path string, content []byte, mode os.FileMode) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(content); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(mode); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
