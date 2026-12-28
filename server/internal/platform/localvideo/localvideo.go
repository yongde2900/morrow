// Package localvideo 是本機開發用的影片服務：用 tusd 接收上傳，ffprobe 讀影片資訊，ffmpeg 擷取縮圖，
// 完成時對 apisrv 自己的 webhook 發出和 Cloudflare Stream 相同格式和簽章的事件。
package localvideo

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/tus/tusd/v2/pkg/filestore"
	tusd "github.com/tus/tusd/v2/pkg/handler"
	"github.com/tus/tusd/v2/pkg/memorylocker"

	"github.com/yongde2900/morrow/server/internal/platform/cloudflare"
)

const (
	uploadsPath = "/dev/video/uploads/"
	videoPath   = "/dev/video/"

	// maxDurationKey 是 tus 上傳的 metadata 鍵名，和 Cloudflare 的 maxDurationSeconds 相同。
	maxDurationKey = "maxDurationSeconds"

	webhookTimeout   = 10 * time.Second
	thumbnailTimeout = 30 * time.Second
)

// idPattern 是影片 id 允許的字元；id 會用來組檔名，所以不接受路徑字元。
var idPattern = regexp.MustCompile(`^[0-9A-Za-z]{1,64}$`)

// Config 是 Host 的設定。
type Config struct {
	// Dir 放上傳的檔案和每支影片的狀態；apisrv 和 worker 要指向同一個目錄。
	Dir string
	// BaseURL 是 apisrv 對外的網址，用來組上傳、播放和縮圖網址，webhook 也送到 BaseURL + "/webhooks/video"。
	BaseURL string
	// WebhookSecret 用來簽 webhook，要和 apisrv 驗證時用的相同；只有呼叫 Run 的 apisrv 需要；沒設時 Run 不送 webhook，worker 可以不設。
	WebhookSecret string
	// HTTPClient 用來送 webhook；nil 時用有時限的預設 client。
	HTTPClient *http.Client
}

// Host 實作 work.VideoHost。
type Host struct {
	cfg   Config
	store filestore.FileStore
	tus   *tusd.Handler
	mux   *http.ServeMux
	mu    sync.Mutex // 保護狀態檔的讀改寫
}

// state 是 <Dir>/<id>.json 的內容。
type state struct {
	Ready      bool  `json:"ready"`
	Failed     bool  `json:"failed"`
	DurationMS int64 `json:"duration_ms"`
	Width      int   `json:"width"`
	Height     int   `json:"height"`
	Public     bool  `json:"public"`
}

// New 建立 Host，並建立 Dir。
func New(cfg Config) (*Host, error) {
	switch {
	case cfg.Dir == "":
		return nil, errors.New("localvideo: Dir is required")
	case cfg.BaseURL == "":
		return nil, errors.New("localvideo: BaseURL is required")
	}
	cfg.BaseURL = strings.TrimRight(cfg.BaseURL, "/")
	if cfg.HTTPClient == nil {
		cfg.HTTPClient = &http.Client{Timeout: webhookTimeout}
	}
	if err := os.MkdirAll(cfg.Dir, 0o750); err != nil {
		return nil, fmt.Errorf("localvideo: create dir: %w", err)
	}

	h := &Host{cfg: cfg, store: filestore.New(cfg.Dir)}
	composer := tusd.NewStoreComposer()
	h.store.UseIn(composer)
	memorylocker.New().UseIn(composer)
	tus, err := tusd.NewHandler(tusd.Config{
		BasePath:              cfg.BaseURL + uploadsPath,
		StoreComposer:         composer,
		NotifyCompleteUploads: true,
		DisableDownload:       true,
	})
	if err != nil {
		return nil, fmt.Errorf("localvideo: create tus handler: %w", err)
	}
	h.tus = tus

	h.mux = http.NewServeMux()
	h.mux.Handle(uploadsPath, http.StripPrefix(uploadsPath, http.HandlerFunc(h.serveUpload)))
	h.mux.HandleFunc(videoPath, h.serveVideo)
	return h, nil
}

// Handler 處理 /dev/video/ 底下的路徑；收到的是完整路徑，不先去掉前綴。
func (h *Host) Handler() http.Handler { return h.mux }

// serveUpload 只接受對既有上傳的請求：上傳一律由 CreateUpload 建立。
func (h *Host) serveUpload(w http.ResponseWriter, r *http.Request) {
	if strings.Trim(r.URL.Path, "/") == "" {
		http.NotFound(w, r)
		return
	}
	h.tus.ServeHTTP(w, r)
}

func (h *Host) path(id string, suffix string) string { return filepath.Join(h.cfg.Dir, id+suffix) }

func (h *Host) exists(id string) bool {
	if !idPattern.MatchString(id) {
		return false
	}
	_, err := os.Stat(h.path(id, ".info"))
	return err == nil
}

// CreateUpload 在本機建立 tus 上傳，大小是 sizeBytes；maxDuration 記在上傳裡，完成時檢查。
func (h *Host) CreateUpload(ctx context.Context, sizeBytes int64, maxDuration time.Duration) (videoID, uploadURL string, err error) {
	upload, err := h.store.NewUpload(ctx, tusd.FileInfo{
		Size:     sizeBytes,
		MetaData: tusd.MetaData{maxDurationKey: strconv.Itoa(int(maxDuration / time.Second))},
	})
	if err != nil {
		return "", "", fmt.Errorf("localvideo: create upload: %w", err)
	}
	info, err := upload.GetInfo(ctx)
	if err != nil {
		return "", "", fmt.Errorf("localvideo: create upload: %w", err)
	}
	return info.ID, h.cfg.BaseURL + uploadsPath + info.ID, nil
}

// readState 讀狀態檔；檔案不存在時回傳零值。
func (h *Host) readState(id string) (state, error) {
	raw, err := os.ReadFile(h.path(id, ".json"))
	if errors.Is(err, os.ErrNotExist) {
		return state{}, nil
	}
	if err != nil {
		return state{}, err
	}
	var s state
	if err := json.Unmarshal(raw, &s); err != nil {
		return state{}, fmt.Errorf("parse %s.json: %w", id, err)
	}
	return s, nil
}

// update 在鎖裡讀、改、寫狀態檔；用暫存檔再改名，讀的人不會讀到寫一半的內容。
func (h *Host) update(id string, fn func(*state)) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	s, err := h.readState(id)
	if err != nil {
		return err
	}
	fn(&s)
	raw, err := json.Marshal(s)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(h.cfg.Dir, id+".json-*.tmp")
	if err != nil {
		return err
	}
	if _, err := tmp.Write(raw); err != nil {
		tmp.Close()
		os.Remove(tmp.Name())
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	if err := os.Rename(tmp.Name(), h.path(id, ".json")); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	return nil
}

func (s state) event(id string) cloudflare.Event {
	return cloudflare.Event{
		VideoID:  id,
		Ready:    s.Ready,
		Failed:   s.Failed,
		Duration: time.Duration(s.DurationMS) * time.Millisecond,
		Width:    s.Width,
		Height:   s.Height,
	}
}

// SetPublic 只記錄狀態；本機播放不檢查簽章。
func (h *Host) SetPublic(_ context.Context, videoID string, public bool) error {
	if !h.exists(videoID) {
		return cloudflare.ErrVideoNotFound
	}
	return h.update(videoID, func(s *state) { s.Public = public })
}

// Delete 刪除影片的所有檔案；影片已經不存在時不算錯誤。
func (h *Host) Delete(_ context.Context, videoID string) error {
	if !idPattern.MatchString(videoID) {
		return nil
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	matches, err := filepath.Glob(h.path(videoID, ".*"))
	if err != nil {
		return err
	}
	for _, p := range append(matches, h.path(videoID, "")) {
		if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("localvideo: delete: %w", err)
		}
	}
	return nil
}

// Status 回傳上傳完成時得到的結果；還沒完成時 Ready、Failed 都是 false，找不到上傳時回傳 cloudflare.ErrVideoNotFound。
func (h *Host) Status(_ context.Context, videoID string) (cloudflare.Event, error) {
	if !h.exists(videoID) {
		return cloudflare.Event{}, cloudflare.ErrVideoNotFound
	}
	s, err := h.readState(videoID)
	if err != nil {
		return cloudflare.Event{}, fmt.Errorf("localvideo: status: %w", err)
	}
	return s.event(videoID), nil
}

// PlaybackURL 回傳原檔的網址。
func (h *Host) PlaybackURL(videoID string) string {
	return h.cfg.BaseURL + videoPath + videoID + ".mp4"
}

// ThumbnailURL 回傳影片在 at 這個時間點的縮圖網址。
func (h *Host) ThumbnailURL(videoID string, at time.Duration) string {
	return h.cfg.BaseURL + videoPath + videoID + "/thumbnail.jpg?time=" + strconv.FormatFloat(at.Seconds(), 'f', -1, 64) + "s"
}

// SignedPlaybackURL 回傳 PlaybackURL：本機不檢查簽章。
func (h *Host) SignedPlaybackURL(videoID string, _ time.Time) string {
	return h.PlaybackURL(videoID)
}

// SignedThumbnailURL 回傳 ThumbnailURL：本機不檢查簽章。
func (h *Host) SignedThumbnailURL(videoID string, at time.Duration, _ time.Time) string {
	return h.ThumbnailURL(videoID, at)
}

// serveVideo 處理 /dev/video/<id>.mp4 和 /dev/video/<id>/thumbnail.jpg。
func (h *Host) serveVideo(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, videoPath)
	if id, ok := strings.CutSuffix(rest, ".mp4"); ok {
		h.servePlayback(w, r, id)
		return
	}
	if id, ok := strings.CutSuffix(rest, "/thumbnail.jpg"); ok {
		h.serveThumbnail(w, r, id)
		return
	}
	http.NotFound(w, r)
}

// readyState 回傳影片的狀態；影片不存在或還沒轉好時回傳 false。
func (h *Host) readyState(id string) (state, bool) {
	if !h.exists(id) {
		return state{}, false
	}
	s, err := h.readState(id)
	if err != nil || !s.Ready {
		return state{}, false
	}
	return s, true
}

func (h *Host) servePlayback(w http.ResponseWriter, r *http.Request, id string) {
	if _, ok := h.readyState(id); !ok {
		http.NotFound(w, r)
		return
	}
	f, err := os.Open(h.path(id, ""))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		http.Error(w, "stat video", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "video/mp4")
	http.ServeContent(w, r, "", fi.ModTime(), f)
}

func (h *Host) serveThumbnail(w http.ResponseWriter, r *http.Request, id string) {
	seconds, err := strconv.ParseFloat(strings.TrimSuffix(r.URL.Query().Get("time"), "s"), 64)
	if err != nil || seconds < 0 || math.IsNaN(seconds) || math.IsInf(seconds, 0) {
		http.Error(w, "time must look like 1.5s", http.StatusBadRequest)
		return
	}
	s, ok := h.readyState(id)
	if !ok {
		http.NotFound(w, r)
		return
	}
	at := time.Duration(seconds * float64(time.Second))
	// 超過影片長度時 ffmpeg 擷取不到畫面，改取最後一刻。
	if last := time.Duration(s.DurationMS)*time.Millisecond - 100*time.Millisecond; at > last {
		at = max(last, 0)
	}

	cache := h.path(id, ".thumb-"+strconv.FormatInt(at.Milliseconds(), 10)+".jpg")
	if _, err := os.Stat(cache); err != nil {
		if err := h.extractThumbnail(r.Context(), id, at, cache); err != nil {
			slog.ErrorContext(r.Context(), "localvideo: thumbnail failed", "video_id", id, "err", err)
			http.Error(w, "thumbnail failed", http.StatusInternalServerError)
			return
		}
	}
	w.Header().Set("Content-Type", "image/jpeg")
	http.ServeFile(w, r, cache)
}

// extractThumbnail 用 ffmpeg 擷取 at 的畫面，先寫暫存檔再改名，同時兩個請求也不會留下半張圖。
func (h *Host) extractThumbnail(ctx context.Context, id string, at time.Duration, dst string) error {
	ctx, cancel := context.WithTimeout(ctx, thumbnailTimeout)
	defer cancel()
	tmp, err := os.CreateTemp(h.cfg.Dir, id+".thumb-*.tmp")
	if err != nil {
		return err
	}
	tmp.Close()
	defer os.Remove(tmp.Name())

	out, err := exec.CommandContext(ctx, "ffmpeg", "-v", "error", "-ss", strconv.FormatFloat(at.Seconds(), 'f', 3, 64),
		"-i", h.path(id, ""), "-frames:v", "1", "-q:v", "3", "-f", "image2", "-y", tmp.Name()).CombinedOutput()
	if err != nil {
		return fmt.Errorf("ffmpeg: %w: %s", err, bytes.TrimSpace(out))
	}
	if fi, err := os.Stat(tmp.Name()); err != nil || fi.Size() == 0 {
		return errors.New("ffmpeg produced no frame")
	}
	return os.Rename(tmp.Name(), dst)
}

// Run 處理 tus 的完成通知，直到 ctx 結束：ffprobe 之後記下結果，並對 BaseURL + "/webhooks/video" 發出簽好的事件。
// 每個上傳各自處理，一支影片卡住不會擋住別的上傳。
// WebhookSecret 沒設時照樣處理上傳、記下結果，只是不送 webhook；tusd 的完成通知沒人讀會讓最後一塊的 PATCH 卡住。
func (h *Host) Run(ctx context.Context) {
	var wg sync.WaitGroup
	defer wg.Wait()
	for {
		select {
		case <-ctx.Done():
			return
		case ev := <-h.tus.CompleteUploads:
			wg.Add(1)
			go func() {
				defer wg.Done()
				h.complete(ctx, ev.Upload)
			}()
		}
	}
}

func (h *Host) complete(ctx context.Context, info tusd.FileInfo) {
	id := info.ID
	s := state{Failed: true}
	res, err := probe(ctx, h.path(id, ""))
	if ctx.Err() != nil {
		return
	}
	switch {
	case err != nil:
		slog.WarnContext(ctx, "localvideo: probe failed", "video_id", id, "err", err)
	case exceedsLimit(res.Duration, info.MetaData[maxDurationKey]):
		slog.WarnContext(ctx, "localvideo: video is too long", "video_id", id, "duration_ms", res.Duration.Milliseconds())
	default:
		s = state{Ready: true, DurationMS: res.Duration.Milliseconds(), Width: res.Width, Height: res.Height}
	}

	// 只更新轉檔結果，保留 SetPublic 已經記下的 public。
	if err := h.update(id, func(cur *state) { s.Public = cur.Public; *cur = s }); err != nil {
		slog.ErrorContext(ctx, "localvideo: save state failed", "video_id", id, "err", err)
		return
	}
	if h.cfg.WebhookSecret == "" {
		slog.WarnContext(ctx, "localvideo: WebhookSecret is not set, skip the webhook", "video_id", id)
		return
	}
	if err := h.sendWebhook(ctx, s.event(id)); err != nil {
		slog.WarnContext(ctx, "localvideo: webhook failed", "video_id", id, "err", err)
	}
}

// durationTolerance 和 work 判定 too_long 的容忍值相同：手機錄 120 秒的影片常常是 120.03 秒。
const durationTolerance = 500 * time.Millisecond

// exceedsLimit 回傳 d 是否超過 maxSeconds（tus metadata 裡的字串）加上容忍值；沒有上限時不算超過。
func exceedsLimit(d time.Duration, maxSeconds string) bool {
	n, err := strconv.Atoi(maxSeconds)
	return err == nil && n > 0 && d > time.Duration(n)*time.Second+durationTolerance
}

// webhookBody 的格式和 Cloudflare 的影片物件相同，cloudflare.ParseWebhook 讀的就是這個。
type webhookBody struct {
	UID           string  `json:"uid"`
	ReadyToStream bool    `json:"readyToStream"`
	Duration      float64 `json:"duration"`
	Input         struct {
		Width  int `json:"width"`
		Height int `json:"height"`
	} `json:"input"`
	Status struct {
		State string `json:"state"`
	} `json:"status"`
}

func (h *Host) sendWebhook(ctx context.Context, ev cloudflare.Event) error {
	var b webhookBody
	b.UID = ev.VideoID
	b.ReadyToStream = ev.Ready
	b.Duration = ev.Duration.Seconds()
	b.Input.Width, b.Input.Height = ev.Width, ev.Height
	switch {
	case ev.Ready:
		b.Status.State = "ready"
	case ev.Failed:
		b.Status.State = "error"
	default:
		b.Status.State = "queued"
	}
	body, err := json.Marshal(b)
	if err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, h.cfg.BaseURL+"/webhooks/video", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Webhook-Signature", cloudflare.SignWebhook(body, h.cfg.WebhookSecret, time.Now()))
	res, err := h.cfg.HTTPClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	io.Copy(io.Discard, res.Body)
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("webhook returned %d", res.StatusCode)
	}
	return nil
}
