package account

import (
	"context"
	"sync"
	"time"

	"github.com/yongde2900/morrow/server/internal/platform/cloudflare"
)

// fakeVideo 記錄 Delete 的呼叫；deleteErr 不為 nil 時 Delete 回傳它。其他方法用不到。
type fakeVideo struct {
	mu        sync.Mutex
	deleteErr error
	deleted   []string
}

func (f *fakeVideo) Delete(_ context.Context, videoID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.deleted = append(f.deleted, videoID)
	return f.deleteErr
}

func (f *fakeVideo) CreateUpload(context.Context, int64, time.Duration) (string, string, error) {
	return "", "", nil
}

func (f *fakeVideo) SetPublic(context.Context, string, bool) error { return nil }

func (f *fakeVideo) Status(context.Context, string) (cloudflare.Event, error) {
	return cloudflare.Event{}, cloudflare.ErrVideoNotFound
}

func (f *fakeVideo) PlaybackURL(string) string { return "" }

func (f *fakeVideo) ThumbnailURL(string, time.Duration) string { return "" }
