// Package videohost 依 VIDEO_HOST 組裝 work.VideoHost，給 apisrv 和 worker 共用。
package videohost

import (
	"cmp"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/yongde2900/morrow/server/internal/domain/work"
	"github.com/yongde2900/morrow/server/internal/platform/cloudflare"
	"github.com/yongde2900/morrow/server/internal/platform/localvideo"
)

// requestTimeout 是呼叫 Cloudflare API 的時限；http.DefaultClient 沒有時限。
const requestTimeout = 30 * time.Second

// New 依 env("VIDEO_HOST") 建立影片服務；沒設定或不認識時回傳錯誤，讓程式啟動失敗。
func New(env func(string) string) (work.VideoHost, error) {
	switch host := env("VIDEO_HOST"); host {
	case "cloudflare":
		return newCloudflare(env)
	case "local":
		return newLocal(env)
	case "":
		return nil, fmt.Errorf("VIDEO_HOST 沒有設定（cloudflare 或 local）")
	default:
		return nil, fmt.Errorf("VIDEO_HOST=%q 不認識（cloudflare 或 local）", host)
	}
}

// newLocal 建立本機開發用的影片服務。LOCAL_VIDEO_WEBHOOK_SECRET 只有 apisrv 會設（它每次啟動隨機產生），
// worker 只用到 VideoHost 的方法，不需要。
func newLocal(env func(string) string) (*localvideo.Host, error) {
	return localvideo.New(localvideo.Config{
		Dir:           cmp.Or(env("LOCAL_VIDEO_DIR"), ".localvideo"),
		BaseURL:       cmp.Or(env("LOCAL_VIDEO_BASE_URL"), "http://localhost:8080"),
		WebhookSecret: env("LOCAL_VIDEO_WEBHOOK_SECRET"),
	})
}

func newCloudflare(env func(string) string) (work.VideoHost, error) {
	var missing []string
	get := func(name string) string {
		v := env(name)
		if v == "" {
			missing = append(missing, name)
		}
		return v
	}
	cfg := cloudflare.StreamConfig{
		AccountID:    get("CLOUDFLARE_ACCOUNT_ID"),
		Token:        get("CLOUDFLARE_STREAM_TOKEN"),
		CustomerCode: get("CLOUDFLARE_STREAM_CUSTOMER_CODE"),
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("VIDEO_HOST=cloudflare 需要設定 %s", strings.Join(missing, "、"))
	}
	return cloudflare.NewStream(cfg, &http.Client{Timeout: requestTimeout}), nil
}
