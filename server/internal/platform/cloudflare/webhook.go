package cloudflare

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"strconv"
	"strings"
	"time"
)

// webhookTolerance 是 webhook 時間戳和現在的最大差距，超過就拒絕。
const webhookTolerance = 5 * time.Minute

// ErrInvalidSignature 表示 Webhook-Signature 缺少、格式錯誤、過期或簽章不符。
var ErrInvalidSignature = errors.New("cloudflare: invalid webhook signature")

// Event 是影片處理的結果，webhook 本文和 Status 的回應都轉成這個型別。
type Event struct {
	VideoID       string
	Ready, Failed bool
	Duration      time.Duration
	Width, Height int
}

// videoObject 是 Cloudflare 的影片物件，webhook 本文和 GET /stream/{uid} 的 result 相同。
// 官方文件：https://developers.cloudflare.com/stream/manage-video-library/using-webhooks/
type videoObject struct {
	UID           string  `json:"uid"`
	ReadyToStream bool    `json:"readyToStream"`
	Duration      float64 `json:"duration"`
	Input         struct {
		Width  int `json:"width"`
		Height int `json:"height"`
	} `json:"input"`
	Status struct {
		State           string `json:"state"`
		ErrorReasonCode string `json:"errorReasonCode"`
		ErrorReasonText string `json:"errorReasonText"`
		// 文件的失敗範例用 errReasonCode、errReasonText，兩種拼法都收。
		ErrReasonCode string `json:"errReasonCode"`
		ErrReasonText string `json:"errReasonText"`
	} `json:"status"`
}

func (v videoObject) event() Event {
	e := Event{
		VideoID:  v.UID,
		Ready:    v.ReadyToStream && v.Status.State == "ready",
		Failed:   v.Status.State == "error",
		Duration: time.Duration(math.Round(v.Duration*1000)) * time.Millisecond,
		Width:    v.Input.Width,
		Height:   v.Input.Height,
	}
	if e.Failed {
		slog.Warn("cloudflare video failed",
			"video_id", v.UID,
			"reason_code", firstNonEmpty(v.Status.ErrorReasonCode, v.Status.ErrReasonCode),
			"reason_text", firstNonEmpty(v.Status.ErrorReasonText, v.Status.ErrReasonText))
	}
	return e
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func sign(secret string, unix int64, body []byte) []byte {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(strconv.FormatInt(unix, 10) + "."))
	mac.Write(body)
	return mac.Sum(nil)
}

// SignWebhook 回傳 Webhook-Signature header 的值，格式和 Cloudflare 相同。
func SignWebhook(body []byte, secret string, now time.Time) string {
	return fmt.Sprintf("time=%d,sig1=%s", now.Unix(), hex.EncodeToString(sign(secret, now.Unix(), body)))
}

// ParseWebhook 驗證 Webhook-Signature（header 的值）並把本文解析成 Event。
// 簽章是 HMAC-SHA256(secret, "<time>.<body>")，時間和 now 差超過 5 分鐘一律拒絕。
func ParseWebhook(header, body []byte, secret string, now time.Time) (Event, error) {
	var unix int64
	var sig []byte
	var haveTime bool
	for _, part := range strings.Split(string(header), ",") {
		key, value, ok := strings.Cut(strings.TrimSpace(part), "=")
		if !ok {
			continue
		}
		switch key {
		case "time":
			t, err := strconv.ParseInt(value, 10, 64)
			if err != nil {
				return Event{}, ErrInvalidSignature
			}
			unix, haveTime = t, true
		case "sig1":
			s, err := hex.DecodeString(value)
			if err != nil {
				return Event{}, ErrInvalidSignature
			}
			sig = s
		}
	}
	if !haveTime || sig == nil {
		return Event{}, ErrInvalidSignature
	}
	if d := now.Sub(time.Unix(unix, 0)); d > webhookTolerance || d < -webhookTolerance {
		return Event{}, ErrInvalidSignature
	}
	if !hmac.Equal(sig, sign(secret, unix, body)) {
		return Event{}, ErrInvalidSignature
	}

	var v videoObject
	if err := json.Unmarshal(body, &v); err != nil {
		return Event{}, fmt.Errorf("cloudflare: parse webhook body: %w", err)
	}
	return v.event(), nil
}
