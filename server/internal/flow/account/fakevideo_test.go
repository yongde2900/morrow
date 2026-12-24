package account

import (
	"context"
	"sync"
	"time"

	"github.com/yongde2900/morrow/server/internal/platform/cloudflare"
)

// fakeVideo 記錄 Delete 的呼叫，用來確認 account 的交易裡沒有呼叫影片服務。其他方法用不到。
type fakeVideo struct {
	mu      sync.Mutex
	deleted []string
}

func (f *fakeVideo) Delete(_ context.Context, videoID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.deleted = append(f.deleted, videoID)
	return nil
}

func (f *fakeVideo) CreateUpload(context.Context, int64, time.Duration) (string, string, error) {
	return "", "", nil
}

func (f *fakeVideo) SetPublic(context.Context, string, bool) error { return nil }

func (f *fakeVideo) Status(context.Context, string) (cloudflare.Event, error) {
	return cloudflare.Event{}, cloudflare.ErrVideoNotFound
}

func (f *fakeVideo) PlaybackURL(string) string { return "" }

func (f *fakeVideo) ThumbnailURL(string, time.Duration) string                  { return "" }
func (f *fakeVideo) SignedPlaybackURL(string, time.Time) string                 { return "" }
func (f *fakeVideo) SignedThumbnailURL(string, time.Duration, time.Time) string { return "" }
