package handler_test

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/yongde2900/morrow/server/internal/platform/cloudflare"
)

// fakeVideo 是 work.VideoHost 的假實作；網址依影片 id 和時間組出，讓測試比對。
type fakeVideo struct {
	mu     sync.Mutex
	nextID int
}

func (f *fakeVideo) CreateUpload(context.Context, int64, time.Duration) (string, string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.nextID++
	id := fmt.Sprintf("video-%d", f.nextID)
	return id, "https://upload.example.com/" + id, nil
}

func (f *fakeVideo) SetPublic(context.Context, string, bool) error { return nil }

func (f *fakeVideo) Delete(context.Context, string) error { return nil }

func (f *fakeVideo) Status(context.Context, string) (cloudflare.Event, error) {
	return cloudflare.Event{}, cloudflare.ErrVideoNotFound
}

func (f *fakeVideo) PlaybackURL(videoID string) string {
	return "https://video.example.com/" + videoID + "/manifest.m3u8"
}

func (f *fakeVideo) ThumbnailURL(videoID string, at time.Duration) string {
	return fmt.Sprintf("https://video.example.com/%s/thumbnails/thumbnail.jpg?time=%dms", videoID, at.Milliseconds())
}

func (f *fakeVideo) SignedPlaybackURL(videoID string, _ time.Time) string {
	return "https://video.example.com/signed/" + videoID + "/manifest.m3u8"
}

func (f *fakeVideo) SignedThumbnailURL(videoID string, at time.Duration, _ time.Time) string {
	return fmt.Sprintf("https://video.example.com/signed/%s/thumbnails/thumbnail.jpg?time=%dms", videoID, at.Milliseconds())
}
