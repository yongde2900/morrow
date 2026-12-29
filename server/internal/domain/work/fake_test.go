package work

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/yongde2900/morrow/server/internal/platform/cloudflare"
)

type createCall struct {
	SizeBytes   int64
	MaxDuration time.Duration
}

type setPublicCall struct {
	VideoID string
	Public  bool
}

// fakeVideo 是記錄呼叫的 VideoHost；測試可以設定各方法的錯誤和 Status 的回應。
type fakeVideo struct {
	mu sync.Mutex

	createErr    error
	deleteErr    error
	setPublicErr error
	// statuses 是 Status 依影片 id 回傳的事件；沒有的 id 回傳 cloudflare.ErrVideoNotFound。
	statuses map[string]cloudflare.Event
	// onCreate 在 CreateUpload 成功回傳前呼叫，模擬交易外檢查之後、交易開始之前發生的事。
	onCreate func()

	created   []createCall
	deleted   []string
	setPublic []setPublicCall
	nextID    int
}

func (f *fakeVideo) CreateUpload(_ context.Context, sizeBytes int64, maxDuration time.Duration) (string, string, error) {
	f.mu.Lock()
	f.created = append(f.created, createCall{sizeBytes, maxDuration})
	if f.createErr != nil {
		f.mu.Unlock()
		return "", "", f.createErr
	}
	f.nextID++
	id := fmt.Sprintf("video-%d", f.nextID)
	onCreate := f.onCreate
	f.mu.Unlock()
	if onCreate != nil {
		onCreate()
	}
	return id, "https://upload.example.com/" + id, nil
}

func (f *fakeVideo) SetPublic(_ context.Context, videoID string, public bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.setPublic = append(f.setPublic, setPublicCall{videoID, public})
	return f.setPublicErr
}

func (f *fakeVideo) Delete(_ context.Context, videoID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.deleted = append(f.deleted, videoID)
	return f.deleteErr
}

func (f *fakeVideo) Status(_ context.Context, videoID string) (cloudflare.Event, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if ev, ok := f.statuses[videoID]; ok {
		return ev, nil
	}
	return cloudflare.Event{}, cloudflare.ErrVideoNotFound
}

func (f *fakeVideo) PlaybackURL(videoID string) string {
	return "https://video.example.com/" + videoID + "/manifest.m3u8"
}

func (f *fakeVideo) ThumbnailURL(videoID string, at time.Duration) string {
	return fmt.Sprintf("https://video.example.com/%s/thumbnails/thumbnail.jpg?time=%ds", videoID, int(at.Seconds()))
}

func (f *fakeVideo) SignedPlaybackURL(videoID string, exp time.Time) string {
	return fmt.Sprintf("https://video.example.com/signed/%s/manifest.m3u8?exp=%d", videoID, exp.Unix())
}

func (f *fakeVideo) SignedThumbnailURL(videoID string, at time.Duration, exp time.Time) string {
	return fmt.Sprintf("https://video.example.com/signed/%s/thumbnails/thumbnail.jpg?time=%dms&exp=%d", videoID, at.Milliseconds(), exp.Unix())
}
