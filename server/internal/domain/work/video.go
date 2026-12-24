package work

import (
	"context"
	"time"

	"github.com/yongde2900/morrow/server/internal/platform/cloudflare"
)

// VideoHost 是影片服務（Cloudflare Stream）中 work 用到的部分；測試時注入 fake。
type VideoHost interface {
	// CreateUpload 建立一次性上傳，回傳影片 id 和 App 直接上傳用的網址。
	CreateUpload(ctx context.Context, sizeBytes int64, maxDuration time.Duration) (videoID, uploadURL string, err error)
	// SetPublic 設定影片可不可以被公開播放。
	SetPublic(ctx context.Context, videoID string, public bool) error
	// Delete 刪除影片；影片已經不存在時不算錯誤。
	Delete(ctx context.Context, videoID string) error
	// Status 查詢影片目前的狀態；影片不存在時回傳 cloudflare.ErrVideoNotFound。
	Status(ctx context.Context, videoID string) (cloudflare.Event, error)
	PlaybackURL(videoID string) string
	ThumbnailURL(videoID string, at time.Duration) string
	// SignedPlaybackURL、SignedThumbnailURL 回傳需要簽章的影片也能用的網址，到 exp 失效；不呼叫 API。
	SignedPlaybackURL(videoID string, exp time.Time) string
	SignedThumbnailURL(videoID string, at time.Duration, exp time.Time) string
}
