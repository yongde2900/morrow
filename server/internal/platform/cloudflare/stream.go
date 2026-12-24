// Package cloudflare 是 Cloudflare Stream 的客戶端和 webhook 驗證。
package cloudflare

import (
	"bytes"
	"context"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const defaultAPIBase = "https://api.cloudflare.com/client/v4"

// Stream API 的路徑，%s 依序填入帳號 ID 和影片 ID（由 apiPath 跳脫）。
const (
	directUploadPath = "/accounts/%s/stream?direct_user=true"
	videoPath        = "/accounts/%s/stream/%s"
	webhookPath      = "/accounts/%s/stream/webhook"
)

// uploadExpiry 是一次性上傳網址的有效時間。
const uploadExpiry = 6 * time.Hour

// ErrVideoNotFound 表示 Cloudflare 沒有這支影片。
var ErrVideoNotFound = errors.New("cloudflare: video not found")

// StreamConfig 是 Stream 的設定；APIBase 空字串時用 Cloudflare 的正式網址，測試填 httptest 的網址。
// SigningKeyID、SigningKey 是簽章網址用的 signing key（POST /stream/keys 建立）。
type StreamConfig struct {
	AccountID, Token, CustomerCode string
	APIBase                        string
	SigningKeyID                   string
	SigningKey                     *rsa.PrivateKey
}

// Stream 呼叫 Cloudflare Stream API。
type Stream struct {
	cfg    StreamConfig
	client *http.Client
}

func NewStream(cfg StreamConfig, client *http.Client) *Stream {
	if cfg.APIBase == "" {
		cfg.APIBase = defaultAPIBase
	}
	return &Stream{cfg: cfg, client: client}
}

type apiError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// apiResponse 是 Cloudflare API 的共同外框。
type apiResponse struct {
	Errors []apiError      `json:"errors"`
	Result json.RawMessage `json:"result"`
}

// StatusError 是 Cloudflare API 回的非 2xx，Errors 是回應裡的 errors。
type StatusError struct {
	Method, Path string
	StatusCode   int
	Errors       []string
}

func (e *StatusError) Error() string {
	msg := fmt.Sprintf("cloudflare: %s %s: status %d", e.Method, e.Path, e.StatusCode)
	if len(e.Errors) > 0 {
		msg += ": " + strings.Join(e.Errors, "; ")
	}
	return msg
}

// do 送出請求，2xx 回傳回應；其他狀態回傳 *StatusError。
func (s *Stream) do(ctx context.Context, method, path string, header http.Header, body any) (*http.Response, []byte, error) {
	var reader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, nil, err
		}
		reader = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, s.cfg.APIBase+path, reader)
	if err != nil {
		return nil, nil, err
	}
	for k, v := range header {
		req.Header[k] = v
	}
	req.Header.Set("Authorization", "Bearer "+s.cfg.Token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := s.client.Do(req)
	if err != nil {
		return nil, nil, fmt.Errorf("cloudflare: %s %s: %w", method, path, err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, nil, fmt.Errorf("cloudflare: %s %s: read body: %w", method, path, err)
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		se := &StatusError{Method: method, Path: path, StatusCode: resp.StatusCode}
		var ar apiResponse
		if json.Unmarshal(data, &ar) == nil {
			for _, e := range ar.Errors {
				se.Errors = append(se.Errors, fmt.Sprintf("%d %s", e.Code, e.Message))
			}
		}
		return resp, data, se
	}
	return resp, data, nil
}

func isStatus(err error, code int) bool {
	var se *StatusError
	return errors.As(err, &se) && se.StatusCode == code
}

// apiPath 用帳號 ID 和 ids 填入路徑 format，每個值都先做路徑跳脫。
func (s *Stream) apiPath(format string, ids ...string) string {
	args := []any{url.PathEscape(s.cfg.AccountID)}
	for _, id := range ids {
		args = append(args, url.PathEscape(id))
	}
	return fmt.Sprintf(format, args...)
}

// CreateUpload 建立一次性的 tus 上傳網址，影片一開始需要簽章才能播放。
// Upload-Metadata 的鍵名（maxDurationSeconds、requiresignedurls、expiry）和 expiry 的 RFC 3339 格式依
// https://developers.cloudflare.com/stream/uploading-videos/direct-creator-uploads/
// 的 Upload-Metadata header syntax 範例：maxDurationSeconds NjAw,requiresignedurls,expiry ...
// 文件沒有寫 expiry 的上限，6 小時是否被接受要在實際帳號上驗證。
func (s *Stream) CreateUpload(ctx context.Context, sizeBytes int64, maxDuration time.Duration) (videoID, uploadURL string, err error) {
	b64 := func(v string) string { return base64.StdEncoding.EncodeToString([]byte(v)) }
	metadata := strings.Join([]string{
		"maxDurationSeconds " + b64(strconv.Itoa(int(maxDuration/time.Second))),
		"requiresignedurls",
		"expiry " + b64(time.Now().Add(uploadExpiry).UTC().Format(time.RFC3339)),
	}, ",")

	header := http.Header{}
	header.Set("Tus-Resumable", "1.0.0")
	header.Set("Upload-Length", strconv.FormatInt(sizeBytes, 10))
	header.Set("Upload-Metadata", metadata)

	resp, _, err := s.do(ctx, http.MethodPost, s.apiPath(directUploadPath), header, nil)
	if err != nil {
		return "", "", err
	}
	videoID, uploadURL = resp.Header.Get("stream-media-id"), resp.Header.Get("Location")
	if videoID == "" || uploadURL == "" {
		return "", "", errors.New("cloudflare: create upload: response is missing stream-media-id or Location")
	}
	return videoID, uploadURL, nil
}

// SetPublic 發布時設為公開（不需要簽章），下架時改回需要簽章。
func (s *Stream) SetPublic(ctx context.Context, videoID string, public bool) error {
	_, _, err := s.do(ctx, http.MethodPost, s.apiPath(videoPath, videoID), nil, map[string]bool{"requireSignedURLs": !public})
	return err
}

// Delete 刪除影片；影片已經不存在時不算錯誤。
func (s *Stream) Delete(ctx context.Context, videoID string) error {
	_, _, err := s.do(ctx, http.MethodDelete, s.apiPath(videoPath, videoID), nil, nil)
	if isStatus(err, http.StatusNotFound) {
		return nil
	}
	return err
}

// Status 查詢影片目前的狀態；影片不存在時回傳 ErrVideoNotFound。
func (s *Stream) Status(ctx context.Context, videoID string) (Event, error) {
	_, data, err := s.do(ctx, http.MethodGet, s.apiPath(videoPath, videoID), nil, nil)
	if isStatus(err, http.StatusNotFound) {
		return Event{}, ErrVideoNotFound
	}
	if err != nil {
		return Event{}, err
	}
	var ar apiResponse
	if err := json.Unmarshal(data, &ar); err != nil {
		return Event{}, fmt.Errorf("cloudflare: parse status: %w", err)
	}
	var v videoObject
	if err := json.Unmarshal(ar.Result, &v); err != nil {
		return Event{}, fmt.Errorf("cloudflare: parse status result: %w", err)
	}
	return v.event(), nil
}

func (s *Stream) host() string {
	return "https://customer-" + s.cfg.CustomerCode + ".cloudflarestream.com/"
}

// PlaybackURL 回傳 HLS 播放網址，不呼叫 API。
func (s *Stream) PlaybackURL(videoID string) string {
	return s.host() + videoID + "/manifest/video.m3u8"
}

// ThumbnailURL 回傳影片在 at 這個時間點的縮圖網址，不呼叫 API。
func (s *Stream) ThumbnailURL(videoID string, at time.Duration) string {
	return s.host() + videoID + "/thumbnails/thumbnail.jpg?time=" + strconv.FormatFloat(at.Seconds(), 'f', -1, 64) + "s"
}

// SetWebhook 把帳號唯一的 webhook 指向 notificationURL，回傳新的 secret。
// 每次呼叫都會換 secret，舊的立刻失效。
func (s *Stream) SetWebhook(ctx context.Context, notificationURL string) (secret string, err error) {
	_, data, err := s.do(ctx, http.MethodPut, s.apiPath(webhookPath), nil, map[string]string{"notificationUrl": notificationURL})
	if err != nil {
		return "", err
	}
	var ar struct {
		Result struct {
			Secret string `json:"secret"`
		} `json:"result"`
	}
	if err := json.Unmarshal(data, &ar); err != nil {
		return "", fmt.Errorf("cloudflare: parse webhook response: %w", err)
	}
	if ar.Result.Secret == "" {
		return "", errors.New("cloudflare: webhook response has no secret")
	}
	return ar.Result.Secret, nil
}
