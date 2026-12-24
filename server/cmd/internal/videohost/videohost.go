// Package videohost 依 VIDEO_HOST 組裝 work.VideoHost，給 apisrv 和 worker 共用。
package videohost

import (
	"cmp"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/yongde2900/morrow/server/internal/domain/work"
	"github.com/yongde2900/morrow/server/internal/platform/cloudflare"
	"github.com/yongde2900/morrow/server/internal/platform/localvideo"
)

// requestTimeout 是呼叫 Cloudflare API 的時限；http.DefaultClient 沒有時限。
const requestTimeout = 30 * time.Second

// New 依環境變數 VIDEO_HOST 建立影片服務；沒設定或不認識時回傳錯誤，讓程式啟動失敗。
func New() (work.VideoHost, error) {
	switch host := os.Getenv("VIDEO_HOST"); host {
	case "cloudflare":
		return newCloudflare()
	case "local":
		return NewLocal("")
	case "":
		return nil, fmt.Errorf("VIDEO_HOST 沒有設定（cloudflare 或 local）")
	default:
		return nil, fmt.Errorf("VIDEO_HOST=%q 不認識（cloudflare 或 local）", host)
	}
}

// NewLocal 建立本機開發用的影片服務。webhookSecret 是發 webhook 時簽章用的密鑰，只有 apisrv 需要
// （它每次啟動隨機產生）；worker 只用到 VideoHost 的方法，傳空字串。
func NewLocal(webhookSecret string) (*localvideo.Host, error) {
	return localvideo.New(localvideo.Config{
		Dir:           cmp.Or(os.Getenv("LOCAL_VIDEO_DIR"), ".localvideo"),
		BaseURL:       cmp.Or(os.Getenv("LOCAL_VIDEO_BASE_URL"), "http://localhost:8080"),
		WebhookSecret: webhookSecret,
	})
}

func newCloudflare() (work.VideoHost, error) {
	var missing []string
	get := func(name string) string {
		v := os.Getenv(name)
		if v == "" {
			missing = append(missing, name)
		}
		return v
	}
	cfg := cloudflare.StreamConfig{
		AccountID:    get("CLOUDFLARE_ACCOUNT_ID"),
		Token:        get("CLOUDFLARE_STREAM_TOKEN"),
		CustomerCode: get("CLOUDFLARE_STREAM_CUSTOMER_CODE"),
		SigningKeyID: get("CLOUDFLARE_STREAM_SIGNING_KEY_ID"),
	}
	keyPEM := get("CLOUDFLARE_STREAM_SIGNING_KEY_PEM")
	if len(missing) > 0 {
		return nil, fmt.Errorf("VIDEO_HOST=cloudflare 需要設定 %s", strings.Join(missing, "、"))
	}
	key, err := cloudflare.ParseSigningKey(keyPEM)
	if err != nil {
		return nil, fmt.Errorf("CLOUDFLARE_STREAM_SIGNING_KEY_PEM 無法使用：%w", err)
	}
	cfg.SigningKey = key
	return cloudflare.NewStream(cfg, &http.Client{Timeout: requestTimeout}), nil
}
