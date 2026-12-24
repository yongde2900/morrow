# 簽章網址 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** server 用 Cloudflare Stream 的 signing key 自己簽 token，讓設計師在自己的作品分頁看到已下架作品的封面、點進去能播放。

**Architecture:** `platform/cloudflare` 用標準庫簽 RS256 JWT，把網址裡的影片 id 換成 token；`work.VideoHost` 多兩個簽章網址的方法；`work.Service.MediaURLs` 依作品狀態決定給公開或簽章網址，`Get` 讓設計師本人取得自己已下架的作品。App 讓已下架的卡片顯示半透明封面、可以點，播放頁顯示「已下架」提示。

**Tech Stack:** Go 標準庫（`crypto/rsa`、`crypto/sha256`、`encoding/pem`、`encoding/base64`）、bun、oapi-codegen；Expo Router、@testing-library/react-native。

Spec：`docs/superpowers/specs/2026-12-24-signed-urls-design.md`。

## Global Constraints

- 一個 PR 只改一端。Part 1（Task 1–3）在 `feat/signed-urls`，只改 server 端（`server/`、`api/openapi.yaml`、兩邊的 `gen/`、`.env.example` 的 server 設定）和這份計畫、spec、`docs/cloudflare-stream.md`、`docs/tech-stack.md`。Part 2（Task 4–5）在從 `feat/signed-urls` 開出的 `feat/signed-urls-app`，只改 `apps/mobile/`（`src/api/gen/` 除外）。
- API 只改說明文字，結構不變，向下相容。
- token：RS256；header `{"alg":"RS256","kid":<key id>}`；claims `{"sub":<影片 id>,"kid":<key id>,"exp":<unix 秒>}`；網址把公開網址中的影片 id 換成 token。
- 簽章網址有效期限 6 小時（`signedURLTTL = 6 * time.Hour`）。
- 已下架作品的簽章網址只給作品的設計師本人；其他人看已下架的作品是 404 `WORK_NOT_FOUND`。
- 不加 JWT 套件，用 Go 標準庫。
- commit 訊息只寫變更內容，不加 `Co-Authored-By` 或其他署名行。
- 每個任務先寫失敗的測試並實際跑一次看到失敗，再實作，完成後 commit。
- 資料庫測試先 `make db-up`。Go 測試在 `server/` 跑 `go test ./...`；App 測試在 `apps/mobile/` 跑 `pnpm jest <路徑>`。
- App 的顏色、字型只從 `@/ui/theme` 取。

---

# Part 1：server（分支 `feat/signed-urls`）

### Task 1：`platform/cloudflare` 簽章網址

**Files:**
- Create: `server/internal/platform/cloudflare/signing.go`、`signing_test.go`
- Modify: `server/internal/platform/cloudflare/stream.go`（`StreamConfig`）

**Interfaces:**
- Produces:
  - `StreamConfig` 加 `SigningKeyID string`、`SigningKey *rsa.PrivateKey`。
  - `func ParseSigningKey(encoded string) (*rsa.PrivateKey, error)`：`encoded` 是 Cloudflare `POST /stream/keys` 回應的 `pem`（base64 編碼的 PEM）；支援 `RSA PRIVATE KEY`（PKCS#1）和 `PRIVATE KEY`（PKCS#8，必須是 RSA）；小於 2048 bits 或 `Validate()` 失敗時回傳錯誤。
  - `func (s *Stream) SignedPlaybackURL(videoID string, exp time.Time) string`
  - `func (s *Stream) SignedThumbnailURL(videoID string, at time.Duration, exp time.Time) string`

- [ ] **Step 1：寫失敗的測試**

`server/internal/platform/cloudflare/signing_test.go`：

```go
package cloudflare

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"strings"
	"testing"
	"time"
)

// testSigningKey 產生一把 2048 bits 的 key，回傳 key 和 Cloudflare 格式（base64 的 PEM）的字串。
func testSigningKey(t *testing.T, pkcs8 bool) (*rsa.PrivateKey, string) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	block := &pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)}
	if pkcs8 {
		der, err := x509.MarshalPKCS8PrivateKey(key)
		if err != nil {
			t.Fatal(err)
		}
		block = &pem.Block{Type: "PRIVATE KEY", Bytes: der}
	}
	return key, base64.StdEncoding.EncodeToString(pem.EncodeToMemory(block))
}

func TestParseSigningKey(t *testing.T) {
	for _, pkcs8 := range []bool{false, true} {
		key, encoded := testSigningKey(t, pkcs8)
		got, err := ParseSigningKey(encoded)
		if err != nil || !got.Equal(key) {
			t.Fatalf("pkcs8=%v: ParseSigningKey() = %v, %v", pkcs8, got, err)
		}
	}
	small, err := rsa.GenerateKey(rand.Reader, 1024)
	if err != nil {
		t.Fatal(err)
	}
	smallPEM := base64.StdEncoding.EncodeToString(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(small)}))
	for name, encoded := range map[string]string{
		"not base64": "%%%",
		"not pem":    base64.StdEncoding.EncodeToString([]byte("hello")),
		"bad der":    base64.StdEncoding.EncodeToString(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: []byte("x")})),
		"too small":  smallPEM,
	} {
		if _, err := ParseSigningKey(encoded); err == nil {
			t.Errorf("%s: ParseSigningKey() error = nil, want an error", name)
		}
	}
}

func TestSignedURLs(t *testing.T) {
	key, _ := testSigningKey(t, false)
	s := NewStream(StreamConfig{CustomerCode: "abc", SigningKeyID: "kid-1", SigningKey: key}, nil)
	exp := time.Unix(1_900_000_000, 0)

	playback := s.SignedPlaybackURL("vid-1", exp)
	thumb := s.SignedThumbnailURL("vid-1", 1500*time.Millisecond, exp)

	const host = "https://customer-abc.cloudflarestream.com/"
	token, ok := strings.CutSuffix(strings.TrimPrefix(playback, host), "/manifest/video.m3u8")
	if !ok || !strings.HasPrefix(playback, host) {
		t.Fatalf("playback = %q", playback)
	}
	if want := host + token + "/thumbnails/thumbnail.jpg?time=1.5s"; thumb != want {
		t.Fatalf("thumbnail = %q, want %q", thumb, want)
	}

	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		t.Fatalf("token = %q, want three parts", token)
	}
	var header, claims map[string]any
	decode := func(s string, v any) {
		b, err := base64.RawURLEncoding.DecodeString(s)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(b, v); err != nil {
			t.Fatal(err)
		}
	}
	decode(parts[0], &header)
	decode(parts[1], &claims)
	if header["alg"] != "RS256" || header["kid"] != "kid-1" {
		t.Errorf("header = %v", header)
	}
	if claims["sub"] != "vid-1" || claims["kid"] != "kid-1" || claims["exp"] != float64(1_900_000_000) {
		t.Errorf("claims = %v", claims)
	}
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if err := rsa.VerifyPKCS1v15(&key.PublicKey, crypto.SHA256, sum[:], sig); err != nil {
		t.Errorf("signature does not verify: %v", err)
	}
}
```

- [ ] **Step 2：跑測試確認失敗**

Run: `cd server && go test ./internal/platform/cloudflare/ -run 'TestParseSigningKey|TestSignedURLs' -v`
Expected：編譯失敗（`ParseSigningKey`、`SigningKeyID` 未定義）。

- [ ] **Step 3：實作**

`stream.go` 的 `StreamConfig`：

```go
// StreamConfig 是 Stream 的設定；APIBase 空字串時用 Cloudflare 的正式網址，測試填 httptest 的網址。
// SigningKeyID、SigningKey 是簽章網址用的 signing key（POST /stream/keys 建立）。
type StreamConfig struct {
	AccountID, Token, CustomerCode string
	APIBase                        string
	SigningKeyID                   string
	SigningKey                     *rsa.PrivateKey
}
```

`signing.go`：

```go
package cloudflare

import (
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"strconv"
	"time"
)

const minSigningKeyBits = 2048

// ParseSigningKey 解析 POST /stream/keys 回應的 pem 欄位（base64 編碼的 PEM 私鑰）。
func ParseSigningKey(encoded string) (*rsa.PrivateKey, error) {
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, fmt.Errorf("cloudflare: signing key is not base64: %w", err)
	}
	block, _ := pem.Decode(raw)
	if block == nil {
		return nil, errors.New("cloudflare: signing key is not PEM")
	}
	var key *rsa.PrivateKey
	switch block.Type {
	case "RSA PRIVATE KEY":
		key, err = x509.ParsePKCS1PrivateKey(block.Bytes)
	case "PRIVATE KEY":
		var parsed any
		if parsed, err = x509.ParsePKCS8PrivateKey(block.Bytes); err == nil {
			var ok bool
			if key, ok = parsed.(*rsa.PrivateKey); !ok {
				err = errors.New("not an RSA key")
			}
		}
	default:
		err = fmt.Errorf("unexpected PEM type %q", block.Type)
	}
	if err != nil {
		return nil, fmt.Errorf("cloudflare: parse signing key: %w", err)
	}
	if key.N.BitLen() < minSigningKeyBits {
		return nil, fmt.Errorf("cloudflare: signing key has %d bits, want at least %d", key.N.BitLen(), minSigningKeyBits)
	}
	if err := key.Validate(); err != nil {
		return nil, fmt.Errorf("cloudflare: invalid signing key: %w", err)
	}
	return key, nil
}

// SignedPlaybackURL 回傳需要簽章的影片也能用的 HLS 網址，到 exp 失效；不呼叫 API。
func (s *Stream) SignedPlaybackURL(videoID string, exp time.Time) string {
	return s.host() + s.token(videoID, exp) + "/manifest/video.m3u8"
}

// SignedThumbnailURL 回傳需要簽章的影片也能用的縮圖網址，到 exp 失效；不呼叫 API。
func (s *Stream) SignedThumbnailURL(videoID string, at time.Duration, exp time.Time) string {
	return s.host() + s.token(videoID, exp) + "/thumbnails/thumbnail.jpg?time=" + strconv.FormatFloat(at.Seconds(), 'f', -1, 64) + "s"
}

// token 是 Cloudflare 的簽章 token：RS256 的 JWT，sub 是影片 id。
func (s *Stream) token(videoID string, exp time.Time) string {
	enc := base64.RawURLEncoding
	header, _ := json.Marshal(struct {
		Alg string `json:"alg"`
		Kid string `json:"kid"`
	}{"RS256", s.cfg.SigningKeyID})
	claims, _ := json.Marshal(struct {
		Sub string `json:"sub"`
		Kid string `json:"kid"`
		Exp int64  `json:"exp"`
	}{videoID, s.cfg.SigningKeyID, exp.Unix()})
	unsigned := enc.EncodeToString(header) + "." + enc.EncodeToString(claims)
	sum := sha256.Sum256([]byte(unsigned))
	// nil rand：PKCS#1 v1.5 簽章是確定性的。ParseSigningKey 已確認 key 有效且夠大，這裡只有程式錯誤才會失敗。
	sig, err := rsa.SignPKCS1v15(nil, s.cfg.SigningKey, crypto.SHA256, sum[:])
	if err != nil {
		panic(fmt.Sprintf("cloudflare: sign token: %v", err))
	}
	return unsigned + "." + enc.EncodeToString(sig)
}
```

- [ ] **Step 4：跑測試確認通過**

Run: `cd server && go test ./internal/platform/cloudflare/ -v`
Expected：PASS。

- [ ] **Step 5：Commit**

```bash
git add server/internal/platform/cloudflare/
git commit -m "Sign Cloudflare Stream URLs with a signing key"
```

### Task 2：`VideoHost` 的簽章方法、本機實作、設定

**Files:**
- Modify: `server/internal/domain/work/video.go`
- Modify: `server/internal/platform/localvideo/localvideo.go`、`localvideo_test.go`
- Modify（實作 `VideoHost` 的 fake）：`server/internal/domain/work/fake_test.go`、`server/internal/handler/fakevideo_test.go`、`server/internal/worker/work_test.go`、`server/internal/flow/account/fakevideo_test.go`、`server/internal/flow/enforcement/enforcement_test.go`
- Modify: `server/cmd/internal/videohost/videohost.go`、`videohost_test.go`
- Modify: `.env.example`、`docs/cloudflare-stream.md`

**Interfaces:**
- Consumes: Task 1 的 `cloudflare.ParseSigningKey`、`StreamConfig.SigningKeyID/SigningKey`、`(*Stream).SignedPlaybackURL/SignedThumbnailURL`。
- Produces:
  - `work.VideoHost` 加 `SignedPlaybackURL(videoID string, exp time.Time) string`、`SignedThumbnailURL(videoID string, at time.Duration, exp time.Time) string`。
  - `work` 的測試 fake（`fake_test.go`）：`SignedPlaybackURL` 回 `"https://video.example.com/signed/" + videoID + "/manifest.m3u8?exp=" + <exp 的 unix 秒>`，`SignedThumbnailURL` 回 `fmt.Sprintf("https://video.example.com/signed/%s/thumbnails/thumbnail.jpg?time=%dms&exp=%d", videoID, at.Milliseconds(), exp.Unix())`。
  - `handler` 的測試 fake（`fakevideo_test.go`）：`SignedPlaybackURL` 回 `"https://video.example.com/signed/" + videoID + "/manifest.m3u8"`，`SignedThumbnailURL` 回 `fmt.Sprintf("https://video.example.com/signed/%s/thumbnails/thumbnail.jpg?time=%dms", videoID, at.Milliseconds())`（不含 exp，handler 測試才能比對固定字串）。
  - `VIDEO_HOST=cloudflare` 需要 `CLOUDFLARE_STREAM_SIGNING_KEY_ID`、`CLOUDFLARE_STREAM_SIGNING_KEY_PEM`。

- [ ] **Step 1：寫失敗的測試**

`localvideo_test.go` 加：

```go
// 本機不檢查簽章，簽章網址就是一般網址。
func TestSignedURLsAreThePlainURLs(t *testing.T) {
	h := newTestHost(t)
	exp := time.Now().Add(time.Hour)
	if got, want := h.SignedPlaybackURL("abc", exp), h.PlaybackURL("abc"); got != want {
		t.Errorf("SignedPlaybackURL() = %q, want %q", got, want)
	}
	if got, want := h.SignedThumbnailURL("abc", 2*time.Second, exp), h.ThumbnailURL("abc", 2*time.Second); got != want {
		t.Errorf("SignedThumbnailURL() = %q, want %q", got, want)
	}
}
```

（`newTestHost` 以 `localvideo_test.go` 既有建立 `Host` 的寫法為準；沒有這個 helper 時，照既有測試建立 `Host` 的方式寫在這個測試裡。）

`videohost_test.go`：`cloudflareEnv()` 加 `"CLOUDFLARE_STREAM_SIGNING_KEY_ID": "kid"`、`"CLOUDFLARE_STREAM_SIGNING_KEY_PEM": <測試 key>`。測試 key 在這個檔案用 `rsa.GenerateKey(rand.Reader, 2048)` 產生、`x509.MarshalPKCS1PrivateKey` + `pem.EncodeToMemory`（type `RSA PRIVATE KEY`）+ `base64.StdEncoding` 編碼，在 `cloudflareEnv` 之外用 package 層級的 `sync.OnceValue` 只產生一次。`TestNewRejectsMissingCloudflareSettings` 的名稱清單加這兩個。另外加：

```go
func TestNewRejectsBadSigningKey(t *testing.T) {
	env := cloudflareEnv()
	env["CLOUDFLARE_STREAM_SIGNING_KEY_PEM"] = "not-a-key"
	setEnv(t, env)
	if _, err := videohost.New(); err == nil || !strings.Contains(err.Error(), "CLOUDFLARE_STREAM_SIGNING_KEY_PEM") {
		t.Fatalf("New() error = %v, want it to name CLOUDFLARE_STREAM_SIGNING_KEY_PEM", err)
	}
}
```

- [ ] **Step 2：跑測試確認失敗**

Run: `cd server && go test ./internal/platform/localvideo/ ./cmd/internal/videohost/ -v`
Expected：編譯失敗（`SignedPlaybackURL` 未定義）或 `TestNewRejectsBadSigningKey`、缺少新設定的案例失敗。

- [ ] **Step 3：實作**

`work/video.go` 的 `VideoHost` 在 `ThumbnailURL` 後面加：

```go
	// SignedPlaybackURL、SignedThumbnailURL 回傳需要簽章的影片也能用的網址，到 exp 失效；不呼叫 API。
	SignedPlaybackURL(videoID string, exp time.Time) string
	SignedThumbnailURL(videoID string, at time.Duration, exp time.Time) string
```

`localvideo.go`（放在 `ThumbnailURL` 後面）：

```go
// SignedPlaybackURL 回傳 PlaybackURL：本機不檢查簽章。
func (h *Host) SignedPlaybackURL(videoID string, _ time.Time) string {
	return h.PlaybackURL(videoID)
}

// SignedThumbnailURL 回傳 ThumbnailURL：本機不檢查簽章。
func (h *Host) SignedThumbnailURL(videoID string, at time.Duration, _ time.Time) string {
	return h.ThumbnailURL(videoID, at)
}
```

五個測試 fake 都加上這兩個方法：`work/fake_test.go`、`handler/fakevideo_test.go` 照上面 Interfaces 的回傳值；`worker/work_test.go`、`flow/account/fakevideo_test.go`、`flow/enforcement/enforcement_test.go` 照它們既有 `ThumbnailURL` 的寫法回傳空字串。

`videohost.go` 的 `newCloudflare`：

```go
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
```

`.env.example`：在 `# CLOUDFLARE_STREAM_CUSTOMER_CODE=` 下面加

```
# 簽章網址用的 signing key（docs/cloudflare-stream.md「建立 signing key」）
# CLOUDFLARE_STREAM_SIGNING_KEY_ID=
# CLOUDFLARE_STREAM_SIGNING_KEY_PEM=
```

`docs/cloudflare-stream.md`：
- 「需要的設定」加兩列：`CLOUDFLARE_STREAM_SIGNING_KEY_ID`（signing key 的 id）、`CLOUDFLARE_STREAM_SIGNING_KEY_PEM`（`POST /stream/keys` 回應的 `pem`，原樣貼上，是 base64 編碼的 PEM）。
- 加一節「建立 signing key」：

  ```bash
  curl -X POST "https://api.cloudflare.com/client/v4/accounts/$CLOUDFLARE_ACCOUNT_ID/stream/keys" \
    -H "Authorization: Bearer $CLOUDFLARE_STREAM_TOKEN"
  ```

  回應的 `result.id` 填 `CLOUDFLARE_STREAM_SIGNING_KEY_ID`，`result.pem` 填 `CLOUDFLARE_STREAM_SIGNING_KEY_PEM`。每個環境（開發、正式）各建一把；私鑰只會出現在這次回應裡，存進設定後不要寫進 repo。server 用它在本機簽 token，不會每次呼叫 API。簽章網址的有效期限是 6 小時。

- [ ] **Step 4：跑測試確認通過**

Run: `cd server && go vet ./... && go test ./...`
Expected：全部 PASS。

- [ ] **Step 5：Commit**

```bash
git add server/ .env.example docs/cloudflare-stream.md
git commit -m "Add signed URLs to the video host and require a Cloudflare signing key"
```

### Task 3：已下架作品給本人簽章網址、API 說明、文件

**Files:**
- Modify: `server/internal/domain/work/service_query.go`、`store.go`
- Test: `server/internal/domain/work/service_query_test.go`、`service_account_test.go`
- Modify: `server/internal/handler/work.go`
- Test: `server/internal/handler/work_test.go`
- Modify: `api/openapi.yaml`；Regenerate：`make gen`
- Modify: `docs/tech-stack.md`

**Interfaces:**
- Consumes: Task 2 的 `VideoHost.SignedPlaybackURL/SignedThumbnailURL` 和兩個測試 fake 的回傳格式。
- Produces:
  - `func (s *Service) MediaURLs(w *Work, now time.Time) (cover, playback string)`：`published` 回公開網址；`hidden` 回 `now + signedURLTTL` 到期的簽章網址；其他狀態回兩個空字串。
  - `func (s *Service) Get(ctx context.Context, workID, viewerID uuid.UUID) (*Detail, error)`：已發布且 `owner_hidden_at` 為空的作品任何人都拿得到；`hidden` 且 `owner_hidden_at` 為空、`designer_id == viewerID` 時也拿得到；其他回 `ErrWorkNotFound`。
  - 移除 `Service.PlaybackURL`、`Service.ThumbnailURL`（改用 `MediaURLs`）和 store 的 `publishedWork`（改用既有的 `workByID`）。

- [ ] **Step 1：寫失敗的 work 測試**

`service_query_test.go`：既有的 `s.Get(ctx, id)` 改成 `s.Get(ctx, id, uuid.Nil)`（`service_account_test.go` 也一樣）。`TestGetHidesEverythingButVisiblePublished` 維持用 `uuid.Nil`（別人）檢查全部都 404。新增：

```go
func TestGetShowsHiddenWorkToItsDesignerOnly(t *testing.T) {
	s, d, _ := newTestService(t)
	ctx := context.Background()
	me, other := newDesigner(t, d), newDesigner(t, d)
	now := time.Now().UTC()
	hidden := insertWorkRow(t, d, me, "hidden", now)
	processing := insertWorkRow(t, d, me, "processing", now)
	ownerHidden := insertWorkRow(t, d, me, "hidden", now)
	if _, err := d.Bun().ExecContext(ctx, "UPDATE works SET owner_hidden_at = now() WHERE id = ?", ownerHidden); err != nil {
		t.Fatal(err)
	}

	got, err := s.Get(ctx, hidden, me)
	if err != nil || got.Work.ID != hidden || got.Work.Status != StatusHidden {
		t.Fatalf("Get(hidden, designer) = %+v, %v", got, err)
	}
	for name, c := range map[string]struct{ id, viewer uuid.UUID }{
		"hidden, other designer": {hidden, other},
		"processing, designer":   {processing, me},
		"owner hidden, designer": {ownerHidden, me},
	} {
		if _, err := s.Get(ctx, c.id, c.viewer); !errors.Is(err, ErrWorkNotFound) {
			t.Errorf("%s: Get() error = %v, want ErrWorkNotFound", name, err)
		}
	}
}

func TestMediaURLs(t *testing.T) {
	s, _, _ := newTestService(t)
	now := time.Unix(1_800_000_000, 0)
	exp := now.Add(6 * time.Hour).Unix()
	for _, tt := range []struct {
		status          Status
		cover, playback string
	}{
		{StatusPublished, "https://video.example.com/v1/thumbnails/thumbnail.jpg?time=1500ms", "https://video.example.com/v1/manifest.m3u8"},
		{StatusHidden, fmt.Sprintf("https://video.example.com/signed/v1/thumbnails/thumbnail.jpg?time=1500ms&exp=%d", exp), fmt.Sprintf("https://video.example.com/signed/v1/manifest.m3u8?exp=%d", exp)},
		{StatusProcessing, "", ""},
		{StatusFailed, "", ""},
	} {
		cover, playback := s.MediaURLs(&Work{Status: tt.status, VideoID: "v1", CoverTimeMS: 1500}, now)
		if cover != tt.cover || playback != tt.playback {
			t.Errorf("%s: MediaURLs() = %q, %q; want %q, %q", tt.status, cover, playback, tt.cover, tt.playback)
		}
	}
}
```

公開網址的期望值以 `work/fake_test.go` 既有 `PlaybackURL`、`ThumbnailURL` 的實際格式為準（先看該檔案，必要時調整上面兩個字串）。

- [ ] **Step 2：跑測試確認失敗**

Run: `cd server && go test ./internal/domain/work/ -run 'TestGet|TestMediaURLs' -v`
Expected：編譯失敗（`Get` 參數數量、`MediaURLs` 未定義）。

- [ ] **Step 3：實作 work**

`service_query.go`：常數區加 `signedURLTTL = 6 * time.Hour // 簽章網址的有效期限；上限是 24 小時`。`Get` 改成：

```go
// Get 回傳 viewerID 看得到的作品：已發布的作品任何人都看得到，已下架的作品只有設計師本人看得到；
// 帳號刪除中（owner_hidden_at）的作品誰都看不到。其他情況回傳 ErrWorkNotFound。
func (s *Service) Get(ctx context.Context, workID, viewerID uuid.UUID) (*Detail, error) {
	w, err := s.store.workByID(ctx, workID)
	if err != nil {
		return nil, err
	}
	if w == nil || !visibleTo(w, viewerID) {
		return nil, ErrWorkNotFound
	}
	d, err := s.designer.Designer(ctx, w.DesignerID)
	if err != nil {
		return nil, err
	}
	details, err := s.details(ctx, []Work{*w}, map[uuid.UUID]designer.Designer{w.DesignerID: *d})
	if err != nil {
		return nil, err
	}
	return &details[0], nil
}

func visibleTo(w *Work, viewerID uuid.UUID) bool {
	if w.OwnerHiddenAt != nil {
		return false
	}
	return w.Status == StatusPublished || (w.Status == StatusHidden && w.DesignerID == viewerID)
}
```

`PlaybackURL`、`ThumbnailURL` 兩個方法換成：

```go
// MediaURLs 回傳作品的封面和播放網址：已發布用公開網址；已下架用 signedURLTTL 後失效的簽章網址
// （只能給設計師本人，由呼叫者負責）；其他狀態沒有可播的影片，回傳空字串。
func (s *Service) MediaURLs(w *Work, now time.Time) (cover, playback string) {
	at := time.Duration(w.CoverTimeMS) * time.Millisecond
	switch w.Status {
	case StatusPublished:
		return s.video.ThumbnailURL(w.VideoID, at), s.video.PlaybackURL(w.VideoID)
	case StatusHidden:
		exp := now.Add(signedURLTTL)
		return s.video.SignedThumbnailURL(w.VideoID, at, exp), s.video.SignedPlaybackURL(w.VideoID, exp)
	default:
		return "", ""
	}
}
```

`store.go`：刪掉 `publishedWork`（已經沒有呼叫者；刪之前 `grep -rn publishedWork server/` 確認）。

- [ ] **Step 4：寫失敗的 handler 測試**

`work_test.go`：
- `TestListMyWorksShowsEveryStatus` 的 hidden 斷言改成：

```go
	if w := byID[workID(hidden)]; w["status"] != "hidden" || w["hiddenReason"] != "違規內容" ||
		w["coverUrl"] != "https://video.example.com/signed/video-3/thumbnails/thumbnail.jpg?time=1500ms" ||
		w["playbackUrl"] != "https://video.example.com/signed/video-3/manifest.m3u8" {
		t.Errorf("hidden = %v", w)
	}
```

（`video-3` 是這個測試第三個建立的作品；以 fake 實際產生的 id 為準。）

- 新增：

```go
func TestHiddenWorkIsVisibleToItsDesignerOnly(t *testing.T) {
	env := newEnv(t)
	authorization, _ := registerDesigner(t, env.srv, env.designers)
	other, _ := registerUser(t, env.srv)
	created := createWork(t, env.srv, authorization, validWork)
	publishWork(t, env, created)
	id := workID(created)
	if _, err := env.db.Bun().ExecContext(context.Background(), "UPDATE works SET status = 'hidden', hidden_reason = '違規內容' WHERE id = ?", id); err != nil {
		t.Fatal(err)
	}

	got := call(t, env.srv, http.MethodGet, "/v1/works/"+id, authorization, "")
	if got.status != http.StatusOK || got.body["status"] != "hidden" || got.body["hiddenReason"] != "違規內容" ||
		got.body["coverUrl"] != "https://video.example.com/signed/video-1/thumbnails/thumbnail.jpg?time=1500ms" ||
		got.body["playbackUrl"] != "https://video.example.com/signed/video-1/manifest.m3u8" {
		t.Fatalf("designer gets hidden work: %d %v", got.status, got.body)
	}
	wantProblem(t, call(t, env.srv, http.MethodGet, "/v1/works/"+id, other, ""), http.StatusNotFound, "WORK_NOT_FOUND")
}
```

- [ ] **Step 5：跑測試確認失敗**

Run: `cd server && go test ./internal/handler/ -run 'TestListMyWorks|TestHiddenWork|TestPublishedWork' -v`
Expected：編譯失敗（`h.work.Get` 參數、`h.work.PlaybackURL` 已移除）或斷言失敗。

- [ ] **Step 6：實作 handler**

`work.go` 的 `GetWork`：

```go
func (h *Handler) GetWork(ctx context.Context, req gen.GetWorkRequestObject) (gen.GetWorkResponseObject, error) {
	userID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, auth.ErrUnauthenticated
	}
	workID, err := uuid.Parse(req.WorkId)
	if err != nil {
		return nil, work.ErrWorkNotFound
	}
	detail, err := h.work.Get(ctx, workID, userID)
	if err != nil {
		return nil, err
	}
	return gen.GetWork200JSONResponse(h.toWork(*detail)), nil
}
```

`toWork` 裡 `if w.Status == work.StatusPublished { … }` 那段換成：

```go
	if cover, playback := h.work.MediaURLs(&w, time.Now()); playback != "" {
		out.CoverUrl, out.PlaybackUrl = &cover, &playback
	}
```

（`w` 是 `toWork` 裡既有的 `d.Work` 變數；以實際名稱為準。）

- [ ] **Step 7：改規格、產生程式碼**

`api/openapi.yaml`：
- `/v1/works/{workId}` 的 `summary` 改成 `取得已發布的作品；設計師本人也能取得自己已下架的作品`。
- `Work.coverUrl`、`Work.playbackUrl` 的 `description` 都改成 `已發布時是公開網址；已下架時只有設計師本人拿得到，是 6 小時後失效的簽章網址；其他狀態沒有`。
- `Work.hiddenReason` 的 `description` 改成 `下架原因，只在設計師本人看自己已下架的作品時有值`。

Run: `make gen`

- [ ] **Step 8：更新開發順序**

`docs/tech-stack.md` §10 表格：#11 那一列換成四列（編號 11a–11d，其他列的編號不動）：

```
| 11a | 簽章網址：設計師看得到自己已下架作品的封面，也能播放 | 8 | |
| 11b | 作品管理頁（畫布 D4）：清單和篩選、設計師自己下架／重新上架（和管理員下架分開）、刪除、置頂 | 11a | |
| 11c | 編輯作品：描述、標籤、服務、封面 | 8 | |
| 11d | 草稿：上傳時存草稿、草稿預覽、草稿發布 | 11a | |
```

表格下方加一行：`- #11 依使用者決定（2026-12-24）拆成 11a–11d 四輪，見 docs/superpowers/specs/2026-12-24-signed-urls-design.md。`

- [ ] **Step 9：跑全部驗證**

Run（repo 根目錄）：`make check-gen && make test && make breaking`
Expected：全部通過；沒有 breaking change。

- [ ] **Step 10：Commit**

```bash
git add server/ api/openapi.yaml apps/mobile/src/api/gen/ docs/tech-stack.md
git commit -m "Give designers signed URLs for their hidden works"
```

---

# Part 2：App（分支 `feat/signed-urls-app`）

server PR 開出、CI 通過之後才開始：`git worktree add .worktrees/signed-urls-app -b feat/signed-urls-app feat/signed-urls`。

### Task 4：自己的作品分頁的已下架卡片

**Files:**
- Modify: `apps/mobile/src/features/work/components/WorkGrid.tsx`、`WorkGrid.test.tsx`

**Interfaces:**
- Produces: `WorkGrid` 的 props 不變。已下架的卡片可以點（呼叫 `onOpen(work.id)`），`accessibilityLabel` 是 `已下架：${work.description || '作品'}`；封面不透明度 0.45。

- [ ] **Step 1：寫失敗的測試**

`WorkGrid.test.tsx` 把既有的 `'shows the hidden reason and does not open a hidden work'` 換成：

```tsx
  it('shows a faded cover for a hidden work and opens it', async () => {
    const { onOpen } = await renderGrid([
      { ...base, status: 'hidden', hiddenReason: '違反社群規範', description: '層次剪', coverUrl: 'https://example.com/signed.jpg' },
    ]);

    expect(screen.getByText('已下架')).toBeTruthy();
    expect(screen.getByText('違反社群規範')).toBeTruthy();
    expect(StyleSheet.flatten(screen.getByTestId(`work-cover-${base.id}`).props.style).opacity).toBe(0.45);

    await fireEvent.press(screen.getByRole('button', { name: '已下架：層次剪' }));

    expect(onOpen).toHaveBeenCalledWith(base.id);
  });

  it('does not open processing or failed works', async () => {
    await renderGrid([
      { ...base, id: 'p1', status: 'processing' },
      { ...base, id: 'f1', status: 'failed' },
    ]);

    expect(screen.queryAllByRole('button', { name: /作品|層次剪/ })).toHaveLength(0);
  });
```

（`base`、`renderGrid` 是檔案裡既有的 helper；`StyleSheet` 從 `react-native` import。若既有 helper 名稱不同，以檔案為準。第二個測試若檔案已有等價的案例，保留既有的即可。）

- [ ] **Step 2：跑測試確認失敗**

Run: `cd apps/mobile && pnpm jest src/features/work/components/WorkGrid`
Expected：FAIL（已下架卡片不能點、沒有 opacity）。

- [ ] **Step 3：實作**

`WorkGrid.tsx` 的 `Tile`：

```tsx
function Tile({ work, onOpen }: { work: Work; onOpen: (id: string) => void }) {
  const hidden = work.status === 'hidden';
  // 已發布和已下架有影片可以播（已下架的是只有本人拿得到的簽章網址）；處理中、失敗沒有。
  const openable = work.status === 'published' || hidden;
  const name = work.description || '作品';
  return (
    <Pressable
      testID={`work-${work.id}`}
      disabled={!openable}
      accessibilityRole={openable ? 'button' : undefined}
      accessibilityLabel={openable ? (hidden ? `已下架：${name}` : name) : undefined}
      style={styles.tile}
      onPress={() => onOpen(work.id)}>
      <View style={styles.cell}>
        {work.coverUrl ? (
          <Image
            testID={`work-cover-${work.id}`}
            source={{ uri: work.coverUrl }}
            style={[StyleSheet.absoluteFill, hidden && styles.fadedCover]}
          />
        ) : null}
        {/* 以下狀態文字和原本一樣 */}
```

（`<View style={styles.cell}>` 之後的處理中、處理失敗、已下架三段維持原樣。）`styles` 加 `fadedCover: { opacity: 0.45 },  // 畫布 D4：已下架的封面半透明`。

- [ ] **Step 4：跑測試確認通過**

Run: `cd apps/mobile && pnpm jest src/features/work && pnpm typecheck && pnpm lint`
Expected：PASS。

- [ ] **Step 5：Commit**

```bash
git add apps/mobile/src/features/work
git commit -m "Show hidden works with a faded cover and let designers open them"
```

### Task 5：播放頁的已下架提示、整合測試

**Files:**
- Modify: `apps/mobile/src/features/work/components/WorkPlayer.tsx`、`WorkPlayer.test.tsx`
- Modify: `apps/mobile/src/__tests__/designer-page-open-work.test.tsx`（或 `__tests__` 裡測「自己的作品分頁點作品」的那個檔案）

**Interfaces:**
- Consumes: Task 4 的已下架卡片（`accessibilityLabel` `已下架：<描述>`）。
- Produces: `WorkPlayer` props 不變；`work.status === 'hidden'` 時在返回鍵下方顯示 `已下架，顧客看不到這支作品`，有 `hiddenReason` 時下一行顯示原因。

- [ ] **Step 1：寫失敗的測試**

`WorkPlayer.test.tsx`（照檔案既有 render 的寫法，`work` fixture 以檔案既有的為準）：

```tsx
  it('tells the designer a hidden work is not visible to customers', async () => {
    await renderPlayer({ ...work, status: 'hidden', hiddenReason: '違反社群規範' });

    expect(screen.getByText('已下架，顧客看不到這支作品')).toBeTruthy();
    expect(screen.getByText('違反社群規範')).toBeTruthy();
  });

  it('shows no notice for a published work', async () => {
    await renderPlayer(work);

    expect(screen.queryByText('已下架，顧客看不到這支作品')).toBeNull();
  });
```

整合測試：在 `__tests__` 裡測「自己的作品分頁點作品」的檔案加一個案例（mock `fetch` 的寫法照檔案既有的）：`GET /v1/me/works` 回一支 `status: 'hidden'`、`hiddenReason: '違反社群規範'`、有 `coverUrl` 和 `playbackUrl` 的作品，`GET /v1/works/<id>` 回同一支；進自己的設計師頁 → 按 `已下架：<描述>` → 看到 `已下架，顧客看不到這支作品` 和原因。

- [ ] **Step 2：跑測試確認失敗**

Run: `cd apps/mobile && pnpm jest src/features/work/components/WorkPlayer src/__tests__`
Expected：新案例 FAIL（沒有提示）。

- [ ] **Step 3：實作**

`WorkPlayer.tsx`：在返回鍵那個 `header` View 後面加（`insets` 是檔案既有的 `useSafeAreaInsets()`）：

```tsx
      {work.status === 'hidden' ? (
        <View pointerEvents="none" style={[styles.notice, { top: insets.top + 60 }]}>
          <Text style={styles.noticeTitle}>已下架，顧客看不到這支作品</Text>
          {work.hiddenReason ? <Text style={styles.noticeReason}>{work.hiddenReason}</Text> : null}
        </View>
      ) : null}
```

`styles` 加：

```ts
  // 壓在影片上，用白字，和影片上其他文字一樣。
  notice: { position: 'absolute', left: 24, right: 24, gap: 2 },
  noticeTitle: { fontFamily: fonts.bold, fontSize: 15, lineHeight: 22, color: colors.onAccent },
  noticeReason: { fontFamily: fonts.regular, fontSize: 13, lineHeight: 18, color: colors.onDarkMuted },
```

（`top` 的 60 是返回鍵（44）加間距；若返回鍵的實際位置不同，對齊到返回鍵正下方。`Text`、`fonts`、`colors` 已 import 時不用重複。）

- [ ] **Step 4：跑全部驗證**

Run（repo 根目錄）：`make db-up && make check-gen && make test && pnpm --filter mobile lint`
Expected：全部通過。

- [ ] **Step 5：Commit**

```bash
git add apps/mobile/src
git commit -m "Tell designers on the player when a work is hidden"
```

- [ ] **Step 6：實機確認（協調者或使用者）**

`VIDEO_HOST=cloudflare`、設定好 signing key：`make work-hide` 下架一支作品 → 自己的作品分頁看到半透明封面 → 點進去能播放、看到提示 → 另一個帳號開同一支作品是「這支作品已經看不到了」。順便確認縮圖的簽章網址格式（`/<TOKEN>/thumbnails/thumbnail.jpg?time=…`）在 Cloudflare 上真的有效，結果記進 `docs/cloudflare-stream.md`。
