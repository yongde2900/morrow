# 簽章網址：設計師看自己已下架的作品

> 日期：2026-12-24
> 狀態：設計確定

開發順序 #11（作品管理）拆成四輪的第一輪（`docs/tech-stack.md` §10）。兩端都要改：先 server PR（分支 `feat/signed-urls`），CI 通過後從 server 分支開 `feat/signed-urls-app` 做 App PR。畫面：[Morrow App 介面設計](https://claude.ai/artifact/TGh3UM5pq6hdryEefizz8E) 的「D4 設計師端：作品管理」中已下架作品的樣子（半透明封面）。

## 為什麼

Cloudflare Stream 的影片一開始需要簽章才能播放，發布時才改成公開，下架時改回需要簽章（`docs/superpowers/specs/2026-12-14-work-upload-design.md`）。到目前為止 server 只產生公開網址，所以已下架的作品沒有封面、也不能播放，連設計師本人都看不到自己被下架的是哪支影片。

作品管理後面幾輪都需要給「不公開的影片」產生網址：D4 的已下架作品封面、草稿預覽。這一輪先把簽章網址做好，用在設計師看自己已下架的作品上。

## #11 的拆分

使用者決定（2026-12-24）把 #11 拆成四輪，依序：

| 輪 | 內容 |
|---|---|
| ① 簽章網址（這一輪） | 設計師看得到自己已下架作品的封面，也能播放 |
| ② 作品管理頁 D4 | 清單和篩選、設計師自己下架／重新上架、刪除、置頂 |
| ③ 編輯作品 | 描述、標籤、服務、封面 |
| ④ 草稿 | 上傳時存草稿、草稿預覽（用這一輪的簽章網址）、草稿發布 |

畫布 D4 上設計師自己的「下架」和現有的 `hidden`（管理員用指令下架，有原因、記在 `moderation`）不是同一件事，兩者要在資料上分開，避免設計師自己把被管理員下架的作品放回去。這留給第 ② 輪設計。

## 範圍

| 這一輪做 | 先不做（等哪一輪） |
|---|---|
| server 用 signing key 自己簽 Cloudflare Stream 的 token | 網址過期時 App 自動換新網址 |
| 設計師在自己的作品分頁看到已下架作品的半透明封面，點了能播放，播放頁標示「已下架」和原因 | 設計師自己下架／重新上架（②）、草稿預覽（④） |
| 其他人看已下架的作品維持 404 | — |

## 做法的選擇

| 做法 | 取捨 |
|---|---|
| **A. 用 signing key 自己簽（採用）** | key 建立一次放進設定，之後 server 在本機簽 JWT，產生網址不呼叫 Cloudflare；符合「請求裡不依賴外部服務」 |
| B. 每支影片呼叫 `POST /stream/{id}/token` | 不用管 key，但清單裡每支已下架作品都打一次 API：變慢、受速率限制、Cloudflare 有問題時清單跟著壞 |

## Server

### Cloudflare 的簽章（依 Cloudflare 文件「Securing your Stream」Option 3）

- 建立 key：`POST https://api.cloudflare.com/client/v4/accounts/{account_id}/stream/keys`，只做一次；回應的 `id` 和 `pem`（base64 編碼的 PEM 私鑰）存進設定。
- token：RS256 簽的 JWT。header `{"alg":"RS256","kid":<key id>}`，claims `{"sub":<影片 id>,"kid":<key id>,"exp":<unix 秒>}`。`exp` 不能超過簽發後 24 小時。
- 網址：把公開網址中的影片 id 換成 token。
  - 播放：`https://customer-<CODE>.cloudflarestream.com/<TOKEN>/manifest/video.m3u8`
  - 縮圖：`https://customer-<CODE>.cloudflarestream.com/<TOKEN>/thumbnails/thumbnail.jpg?time=<秒>s`（縮圖的格式文件沒有直接寫，實作時用真的 Cloudflare 帳號確認一次，結果記進 `docs/cloudflare-stream.md`）。

### 設定

- 新增 `CLOUDFLARE_STREAM_SIGNING_KEY_ID`、`CLOUDFLARE_STREAM_SIGNING_KEY_PEM`（`POST /stream/keys` 回應的 `pem`，base64 編碼）。`VIDEO_HOST=cloudflare` 時必填，缺少或解析不了私鑰時啟動失敗（和其他必填設定一樣）。
- `.env.example` 加這兩個（註解掉，和其他 Cloudflare 設定一樣）。`docs/cloudflare-stream.md` 的「需要的設定」和「本機步驟」加上建立 key 的步驟。
- 組裝在 `server/cmd/internal/videohost`。

### 影片服務

`work.VideoHost` 加：

```go
// SignedPlaybackURL、SignedThumbnailURL 回傳需要簽章的影片也能用的網址，到 exp 失效；不呼叫 API。
SignedPlaybackURL(videoID string, exp time.Time) string
SignedThumbnailURL(videoID string, at time.Duration, exp time.Time) string
```

- `platform/cloudflare`：`Config` 加 `SigningKeyID string`、`SigningKey *rsa.PrivateKey`；用標準庫（`crypto/rsa`、`crypto/sha256`、`encoding/base64`、`encoding/json`）簽，不加 JWT 套件。簽章只有 key 有問題才會失敗，而 `ParseSigningKey` 在啟動時就檢查 key（`Validate()`、至少 2048 bits），所以方法不回傳 error。
- `platform/localvideo`：本機不檢查簽章，直接回傳 `PlaybackURL`、`ThumbnailURL` 的結果。
- 測試用的 fake（`handler` 的 `fakevideo_test.go` 等）一起實作這兩個方法。

### work 領域

- 有效期限常數 `signedURLTTL = 6 * time.Hour`。
- 新增給 handler 用的方法，依作品狀態決定網址（取代 handler 自己判斷 `published`）：

```go
// MediaURLs 回傳作品的封面和播放網址：已發布用公開網址；已下架用簽章網址（只給設計師本人看，呼叫者負責權限）；
// 其他狀態沒有可播的影片，回傳空字串。
func (s *Service) MediaURLs(w *Work, now time.Time) (cover, playback string)
```

- `Work`（`GET /v1/works/{id}`）：目前只回傳已發布的作品。改成：作品已下架、而且要求的人是作品的設計師本人時也回傳；其他人仍然是 `ErrWorkNotFound`。處理中、處理失敗的作品，本人也維持 `ErrWorkNotFound`（沒有可播的影片，App 也不會開這一頁）。

### handler

- `toWork`：`coverUrl`、`playbackUrl` 改用 `MediaURLs`，空字串時不填。`hiddenReason` 照舊只在 `hidden` 時填。
- `GET /v1/works/{id}` 回傳已下架作品時一樣帶 `hiddenReason`。

### API

只改說明文字，結構不變，向下相容：

- `Work.coverUrl`、`Work.playbackUrl`：「已發布時是公開網址；已下架時只有設計師本人拿得到，是 6 小時後失效的簽章網址；其他狀態沒有」。
- `Work.hiddenReason`：「下架原因，只在設計師本人看自己已下架的作品時有值」。
- `GET /v1/works/{workId}` 的 summary：「取得已發布的作品；設計師本人也能取得自己已下架的作品」。

### 文件

- `docs/tech-stack.md` §10：#11 拆成 11a–11d 四列（照上面的表）。11a、11c 依賴 8；11b（D4 要顯示已下架作品的封面）和 11d（草稿預覽）依賴 11a。
- `docs/superpowers/specs/2026-12-14-work-upload-design.md` 不改（歷史紀錄），這份 spec 取代它「已下架作品沒有封面」的決定。

## App

### 自己的作品分頁（`features/work/components/WorkGrid.tsx`）

- 已下架的卡片：有 `coverUrl` 時顯示封面，不透明度 0.45（畫布 D4），上面維持「已下架」和原因。
- 已下架的卡片可以點：`accessibilityRole="button"`，`accessibilityLabel` 是「已下架：<描述，沒有描述時是『作品』>」，點了呼叫 `onOpen`。
- 處理中、處理失敗的卡片維持不能點。
- 導覽不改：`app/designers/[id]/index.tsx` 已經是「已發布進影片流，其他開 `/works/{id}`」。

### 作品播放頁（`app/works/[id].tsx`、`features/work/components/WorkPlayer.tsx`）

- 作品狀態是 `hidden` 時，播放器上方（返回鍵下方）顯示一條提示：「已下架，顧客看不到這支作品」，有 `hiddenReason` 時下一行顯示原因。提示壓在影片上，用白字（和影片上其他文字一樣）。
- 播放、封面直接用 server 給的網址。網址過期時播放失敗的處理維持現狀（返回再進來會重新取得）。

## 驗證

- server：`make check-gen`、`make test`。測試涵蓋：cloudflare 用測試用的 RSA key 簽出的 token（header 的 `kid`、claims 的 `sub`／`kid`／`exp`、用公鑰驗得過簽章、網址格式）；解析設定中的 PEM（正確、格式錯誤）；`MediaURLs` 各狀態；`GET /v1/works/{id}` 本人看已下架有簽章網址和原因、別人看 404、本人看處理中 404；`GET /v1/me/works` 已下架作品有簽章網址、已發布維持公開網址。
- App：`pnpm --filter mobile lint`、`make test`。jest 涵蓋：`WorkGrid` 已下架卡片有封面、可以點、無障礙名稱；處理中仍不能點；`WorkPlayer` 已下架有提示和原因、已發布沒有；整合測試從自己的作品分頁點已下架作品進播放頁看到提示。
- 實機（`VIDEO_HOST=cloudflare`）：用 `make work-hide` 下架一支作品，自己的作品分頁看得到半透明封面，點進去能播放；用另一個帳號開同一支作品的網址是「這支作品已經看不到了」。
