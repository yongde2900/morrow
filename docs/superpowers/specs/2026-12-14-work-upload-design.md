# 作品上傳與發布

> 日期：2026-12-14
> 狀態：設計確定

開發順序 2.3 的第一輪（`docs/tech-stack.md` §10），在店家頁之前做（店家頁和影片流都要有作品才有意義）。兩端都要改：先 server PR，CI 通過後開始 App PR。畫面：[Morrow App 介面設計](https://claude.ai/artifact/TGh3UM5pq6hdryEefizz8E) 的 D3 上傳作品（刪減後）。2.3 拆成兩輪：這一輪「上傳與發布」，下一輪「作品管理」（D4）。

## 為什麼

Morrow 是短影音平台，設計師頁的作品分頁、影片流、店家頁、按讚和留言，都要先有作品。現在設計師只能填資料，沒辦法上傳影片。

影片服務做成 interface，有兩個實作：Cloudflare Stream，以及本機的假服務。本機實作讓 `make test`、CI 和離線開發不需要 Cloudflare，整條流程也能在模擬器上跑完。Cloudflare 實作在開發時用 tunnel 接收 webhook，實際跑一次驗證（見「驗證」）。

## 範圍

| 這一輪做 | 先不做（等誰） |
|---|---|
| 設計師上傳 120 秒以內的直式影片，填描述、風格標籤、關聯服務，自己選封面秒數 | 存草稿、編輯、下架、刪除、置頂（下一輪作品管理） |
| 上傳用 tus，網路中斷自動續傳 | App 關掉之後續傳；設計師預覽還沒發布的影片（下一輪，需要簽章網址） |
| 轉檔完成後經過「審核作品」工作，這一輪一律發布 | 自動審核（上架前接 Rekognition） |
| 設計師頁的作品分頁：已發布作品的封面格狀清單；自己的頁面也看得到處理中、處理失敗、已下架 | Before / After |
| 作品播放頁：全螢幕直式播放、描述、標籤、關聯服務 | 上下滑、按讚、留言（影片流、2.4） |
| 風格標籤：設計師自由輸入，有自動建議 | 合併重複標籤的指令（真的困擾再做） |
| 管理員用指令下架、恢復作品（`flow/enforcement`，`moderation` 留下紀錄） | 推播通知 |
| 本機假的影片服務（tus、ffprobe、ffmpeg、模擬 webhook） | |
| 定期向影片服務查詢處理中作品的狀態，補上漏掉的 webhook | |
| 在交易裡排 River 工作的 insert client、請求大小上限（2.3 前的待辦） | |
| 刪除中帳號隱藏作品；刪除帳號時刪除作品和影片 | |

## 做法的選擇

**本機開發用什麼影片服務**（使用者選 A；當時還沒有 Cloudflare 帳號，現在有了，A 仍然保留給 `make test`、CI 和離線開發）：

| 做法 | 取捨 |
|---|---|
| **A. 本機假的影片服務（採用）** | 除了 Cloudflare 本身，整條流程都能在模擬器上驗證；多維護一份本機實作 |
| B. 只在測試裡用假的實作 | 工作量最小；App 沒辦法真的上傳，最容易出問題的上傳那段延後 |
| C. 先做不需要上傳的功能 | 影片流和店家頁都在等上傳，只是把卡住的時間往後推 |

**發布前要不要人工審核**（使用者選 B）：

| 做法 | 取捨 |
|---|---|
| A. 一律先人工審核 | 最安全；每支都要等管理員 |
| **B. 轉檔完成就發布，事後處理（採用）** | 設計師幾分鐘內看到作品；上傳者都是核准過的設計師。Apple 審核指南 1.2 要求「發布前過濾」，所以**上架前**在轉檔完成和發布之間接 Rekognition 抽畫面審核（使用者已同意），被標記的作品進入 `pending_review` 交給管理員 |
| C. 新設計師的前幾支先審核 | 要多做「信任」的判斷，MVP 不划算 |

Rekognition 的成本：每支抽 8 張畫面，每張 $0.001（前 12 個月每月 1,000 張免費）；每月 800 支約 $6.4。Sightengine 約 $81、Rekognition 影片審核約 $40（2026-12 官網）。

**風格標籤**（使用者選 C）：

| 做法 | 取捨 |
|---|---|
| A. 完全自由標籤 | 同一個風格會分裂成很多寫法；風格偏好沒有清單可選 |
| B. 設計師提議、管理員核准 | 清單乾淨，但每個新風格都要使用者判斷，而使用者不是設計師 |
| **C. 自由標籤加自動建議（採用）** | 輸入時先建議別人用過的標籤和使用次數，用不到才新增；風格偏好直接取最常用的標籤。不用維護清單，少量重複可以接受 |

## Server

### 影片服務

`work` 定義只含所需方法的 interface `VideoHost`（方法只用標準型別和 `platform/cloudflare` 的 `Event`），兩個實作，`cmd/apisrv` 和 `cmd/worker` 依 `VIDEO_HOST`（`local` 或 `cloudflare`，沒設定時啟動失敗）組裝：

| 方法 | 說明 |
|---|---|
| `CreateUpload(ctx, sizeBytes int64, maxDuration time.Duration) (videoID, uploadURL string, err error)` | 建立一次性 tus 上傳網址；影片一開始需要簽章才能播放 |
| `SetPublic(ctx, videoID string, public bool) error` | 發布時設為公開；下架時改回需要簽章 |
| `Delete(ctx, videoID string) error` | 刪除影片；影片已經不存在時不算錯誤 |
| `Status(ctx, videoID string) (cloudflare.Event, error)` | 查詢影片目前的狀態，給對帳工作用；還在上傳或轉檔時 `Ready`、`Failed` 都是 false；影片不存在時回傳 `cloudflare.ErrVideoNotFound` |
| `PlaybackURL(videoID string) string`、`ThumbnailURL(videoID string, at time.Duration) string` | 組網址，不呼叫 API |

**`platform/cloudflare`**（等有帳號才驗證）：
- `CreateUpload`：`POST /accounts/{account_id}/stream?direct_user=true`，帶 `Tus-Resumable: 1.0.0`、`Upload-Length`、`Upload-Metadata`（`maxDurationSeconds` 120、`requiresignedurls`、`expiry` 6 小時後）。回應的 `Location` 是上傳網址，`stream-media-id` 是影片 id。
- `SetPublic`：`POST /accounts/{account_id}/stream/{uid}`，本文 `{"requireSignedURLs": <!public>}`。
- `Delete`：`DELETE /accounts/{account_id}/stream/{uid}`，404 視為成功。
- `Status`：`GET /accounts/{account_id}/stream/{uid}`，回應的 `result` 和 webhook 本文是同一種影片物件，用同一段解析轉成 `Event`；404 回傳 `ErrVideoNotFound`。
- 播放網址 `https://customer-<code>.cloudflarestream.com/<uid>/manifest/video.m3u8`；縮圖 `…/<uid>/thumbnails/thumbnail.jpg?time=<秒>s`。
- webhook 驗證：`Webhook-Signature: time=<unix>,sig1=<hex>`，`sig1` 是用 webhook secret 對 `<time>.<body>` 算的 HMAC-SHA256；時間差超過 5 分鐘拒絕。驗證和解析放在這個 package（`ParseWebhook(header, body []byte, secret string, now time.Time) (Event, error)`），`Event` 只有 `VideoID`、`Ready bool`、`Failed bool`、`Duration`、`Width`、`Height`。
- 影片物件的欄位（webhook 本文和 `Status` 的回應相同）：`uid` → `VideoID`；`readyToStream` 為 true 且 `status.state` 是 `ready` → `Ready`；`status.state` 是 `error` → `Failed`（`status.errorReasonCode`、`errorReasonText` 寫進 log）；`duration`（秒，浮點數）→ `Duration`；`input.width`、`input.height` → `Width`、`Height`。
- webhook 訂閱：**一個 Cloudflare 帳號只能有一個 webhook**，而且 Cloudflare 不會送到 `localhost` 或內網 IP。用 `PUT /accounts/{account_id}/stream/webhook`（本文 `{"notificationUrl": "<公開網址>/webhooks/video"}`）設定，回應的 `secret` 就是 `CLOUDFLARE_STREAM_WEBHOOK_SECRET`。**每次 `PUT` 都會換一個新的 secret**，舊的立刻失效，所以要用新回應裡的 secret 更新設定並重啟 `apisrv`，不然所有 webhook 都會因為簽章錯誤收到 401。開發和正式環境各用一個 Cloudflare 帳號，避免互相蓋掉 webhook 網址，也避免一邊的 `PUT` 讓另一邊的 secret 失效。開發時用 Quick Tunnel（`cloudflared tunnel --url http://localhost:8080`）取得公開網址；網址每次啟動都會變，要重新設定 webhook。步驟寫在 `docs/cloudflare-stream.md`。
- `make stream-webhook url=<公開網址>`（`cmd/stream-webhook`，開發用）：讀 `CLOUDFLARE_ACCOUNT_ID`、`CLOUDFLARE_STREAM_TOKEN`，呼叫上面的 `PUT`（網址自動加上 `/webhooks/video`），把回應的 secret 寫進根目錄 `.env` 的 `CLOUDFLARE_STREAM_WEBHOOK_SECRET`（沒有這一行就新增，其他行不動），不在終端機印出 secret；最後提醒重啟 `apisrv`。API 回錯誤時印出 Cloudflare 的 `errors` 並以非 0 結束，`.env` 不變。正式環境不用這個指令，直接呼叫 API 並把 secret 放進部署平台的 secret 設定。
- `Makefile` 的 `export` 加上 `VIDEO_HOST`、`LOCAL_VIDEO_DIR`、`LOCAL_VIDEO_BASE_URL` 和四個 `CLOUDFLARE_*`，讓 `.env` 的設定傳給 `make api`、`make worker`；`.env.example` 補上這些變數的註解範例（不放真的值）。
- 設定：`CLOUDFLARE_ACCOUNT_ID`、`CLOUDFLARE_STREAM_TOKEN`（需要 Stream Write 權限）、`CLOUDFLARE_STREAM_CUSTOMER_CODE`、`CLOUDFLARE_STREAM_WEBHOOK_SECRET`。
- 測試用 `httptest` 假的 Cloudflare API，驗證送出的請求和解析回應（包括 `Status` 的處理中、完成、失敗、404）；`ParseWebhook` 用固定的 secret 和本文測簽章、過期、格式錯誤。

**`platform/localvideo`**（開發用）：
- 用 `github.com/tus/tusd/v2` 的 handler 接收上傳，掛在 `apisrv` 的 `/dev/video/uploads/`，檔案存在 `LOCAL_VIDEO_DIR`（預設 `server/.localvideo/`，加進 `.gitignore`）。`CreateUpload` 在本機建立 tus 上傳（大小即 `sizeBytes`），回傳完整網址。
- 上傳完成時：用 `ffprobe` 讀長度、寬高，用和 Cloudflare 相同的格式和簽章，對 `apisrv` 自己的 webhook 網址發出事件（`ffprobe` 失敗時發失敗事件）。長度超過上限也發失敗事件，模擬 Cloudflare 的 `maxDurationSeconds`。
- `Status`：回傳上傳完成時 `ffprobe` 得到的結果（和發出的 webhook 相同）；還沒上傳完成時 `Ready`、`Failed` 都是 false；找不到上傳時回傳 `cloudflare.ErrVideoNotFound`。
- 播放：`/dev/video/<id>.mp4` 直接提供原檔；縮圖：`/dev/video/<id>/thumbnail.jpg?time=<秒>s`，用 `ffmpeg` 擷取並快取。`SetPublic` 只記錄狀態，本機不檢查簽章。
- 網址前綴用 `LOCAL_VIDEO_BASE_URL`（預設 `http://localhost:8080`）。
- 只在 `VIDEO_HOST=local` 時掛上這些路由。需要 `ffmpeg` 的測試在找不到 `ffmpeg`、`ffprobe` 時 `t.Skip`，`make test` 和 CI 不需要安裝。

### 資料

新表都在 `work` 領域。

`style_categories`：`id` `text` PK（例如 `hair`）、`name` `text` NOT NULL、`position` `integer` NOT NULL。migration 放入 `hair`／「美髮」。

`style_tags`：

| 欄位 | 型別 | 說明 |
|---|---|---|
| `id` | `uuid` PK | |
| `category_id` | `text` NOT NULL，FK `style_categories(id)` | |
| `name` | `text` NOT NULL | 正規化後的標籤（見驗證） |
| `created_at` | `timestamptz` NOT NULL | |

唯一索引 `(category_id, name)`。migration 放入約 15 個初始美髮標籤（層次剪、鎖骨髮、奶茶棕、霧感、挑染、羊毛捲、韓系、空氣瀏海等，實作者補齊台灣髮廊常見說法）。

`works`：

| 欄位 | 型別 | 說明 |
|---|---|---|
| `id` | `uuid` PK | |
| `designer_id` | `uuid` NOT NULL，FK `designers(user_id)` | 跨領域，不寫 `ON DELETE` |
| `video_id` | `text` NOT NULL UNIQUE | 影片服務的 id |
| `status` | `text` NOT NULL，CHECK 在 `processing`、`failed`、`published`、`hidden` | 見狀態 |
| `description` | `text` NOT NULL DEFAULT '' | |
| `service_id` | `uuid` NULL，FK `designer_services(id)` `ON DELETE SET NULL` | 刪掉服務時作品保留 |
| `tag_ids` | `uuid[]` NOT NULL DEFAULT '{}' | 風格標籤（`style_tags` 的 id），依設計師填寫的順序 |
| `cover_time_ms` | `integer` NOT NULL | |
| `duration_ms`、`width`、`height` | `integer` NULL | 轉檔完成時填 |
| `failure_reason` | `text` NULL | `transcode_failed`、`upload_expired`、`not_vertical`、`too_long` |
| `hidden_reason` | `text` NULL | 管理員下架的原因 |
| `owner_hidden_at` | `timestamptz` NULL | 刪除中帳號隱藏 |
| `created_at`、`published_at` | `timestamptz` | |

索引：`(designer_id, created_at DESC, id DESC)`（外鍵和清單分頁）、`service_id`、`(status, created_at)`（找逾時的處理中作品）、`tag_ids` 的 GIN 索引（`tag_ids @> ARRAY[標籤 id]` 找有某個標籤的作品）。

標籤直接存在作品的 `tag_ids`，不另建關聯表：陣列本身保留順序，建立和讀取作品都不用多一張表。陣列元素不能設外鍵，靠「標籤不刪除」保證不會指到不存在的標籤；之後合併重複標籤時用 `array_replace` 更新作品。

`docs/tech-stack.md` 的 `work` 狀態改成這一輪實際用到的四個，並註明 `pending_review` 在接自動審核時加入、`draft` 在作品管理那一輪加入。

### 狀態

```
建立作品 → processing ──轉檔完成──→ 排「審核作品」工作 → published ⇄ hidden（管理員）
                     └─轉檔失敗／24 小時沒完成／不是直式／超過 120 秒──→ failed
```

- **建立**：`POST /v1/me/works` 先檢查設計師和服務，再呼叫 `CreateUpload`（交易裡不呼叫外部服務），最後在交易裡建立標籤和作品（`processing`）。`CreateUpload` 失敗時不留下作品和新標籤。交易失敗時不刪影片：上傳網址沒有交給 App，Cloudflare 預扣的儲存額度（`maxDurationSeconds`）在網址過期時退回，不計費。
- **影片事件**：`work.Service.HandleVideoEvent(ctx, cloudflare.Event)` 處理轉檔結果。webhook 和對帳工作都呼叫它，所以同一個事件來兩次也安全。
  - 找不到影片 id、或作品已經不是 `processing` → 什麼都不做。
  - 失敗事件 → `failed`（`transcode_failed`）。
  - 完成事件：寬度 ≥ 高度 → `failed`（`not_vertical`）；長度超過 120.5 秒 → `failed`（`too_long`）；否則在同一個交易裡填長度和寬高，並排 `work.ModerateArgs{WorkID}`。
  - `Ready`、`Failed` 都是 false（還在處理）→ 什麼都不做。
- **webhook**：`POST /webhooks/video`（不在 OpenAPI 規格裡，因為要讀原始本文驗簽章；在 `handler` 用一般的 chi route 實作）。簽章錯誤 → 401；否則呼叫 `HandleVideoEvent` 並回 200（包括什麼都沒做的情況），處理出錯時回 500，讓 Cloudflare 重送。
- **審核作品工作**（`worker`）：作品仍是 `processing` 才處理；呼叫 `SetPublic(true)`，成功後設為 `published`、填 `published_at`。重複執行安全。上架前在這裡接 Rekognition。
- **對帳和逾時**：webhook 可能漏掉（服務暫時無法連線、Cloudflare 重送也失敗、開發時 tunnel 沒開），所以 `worker` 每 5 分鐘找 `created_at` 超過 10 分鐘還是 `processing` 的作品（依 `created_at` 由舊到新，每次最多 100 個）：
  - 超過 24 小時 → 設為 `failed`（`upload_expired`），並呼叫 `Delete`（失敗只寫 log）。
  - 其他的呼叫 `Status`：拿到結果就交給 `HandleVideoEvent`；`ErrVideoNotFound`（例如還沒開始上傳）或其他錯誤就跳過，寫 log，等下一輪。
- **取消上傳**：設計師離開上傳畫面（確認取消）時，App 呼叫 `DELETE /v1/me/works/{workId}`。只能刪除自己的 `processing` 作品，其他狀態 409 `WORK_NOT_CANCELLABLE`；刪除前呼叫 `Delete`（失敗只寫 log，影片會在上傳網址過期後失效）。這是這一輪唯一的刪除，一般的刪除作品在下一輪。
- **下架和恢復**：照 `CLAUDE.md`，管理員的審核決定放在 `flow/enforcement`，紀錄存在 `moderation`。
  - `moderation` 新增 `moderation_actions`：`id`、`target_type`（`work`）、`target_id`（只存 id，不設外鍵）、`action`（`hide`、`unhide`）、`reason`、`created_at`；索引 `(target_type, target_id)`。`moderation.Service.Record(ctx, ...)`。
  - `work` 提供 `Hide(ctx, workID, reason)`（`published` → `hidden`，`SetPublic(false)`，存 `hidden_reason`）、`Unhide(ctx, workID)`（`hidden` → `published`，`SetPublic(true)`，清掉原因）；狀態不對時 409 `WORK_STATUS_CONFLICT`。
  - `flow/enforcement` 的 `HideWork`、`UnhideWork` 在同一個交易裡呼叫 `work` 和 `moderation.Record`。`SetPublic` 在交易提交後呼叫，失敗時回傳錯誤，重新執行指令是安全的。
  - `cmd/work-review`：`make work-hide id=<id> reason="<原因>"`（原因 1–200 字）、`make work-unhide id=<id>`。

### 在交易裡排 River 工作

照 `CLAUDE.md`「交易」：`platform/river` 新增用 `riverdatabasesql` 的 insert-only client，從 context 裡的 `bun.Tx` 取 `*sql.Tx` 排工作。webhook 的狀態更新和排工作在同一個交易裡提交。`ModerateArgs` 放在 `work` package，`Worker` 實作放在 `worker`。

### 驗證

- **描述**：0–300 字。每一行用 `textutil.Normalize` 處理（因此保留換行，其他控制字元拒絕），最多 10 行。錯誤 `INVALID_DESCRIPTION`。
- **標籤**：1–5 個（`INVALID_TAGS`）。每個標籤：NFKC 正規化（全形轉半形）、去掉開頭的 `#`、`textutil.Normalize`、英文轉小寫；1–20 字；不能含空白或 `#`（`INVALID_TAG`，錯誤的 `detail` 帶出是哪一個標籤）。正規化後重複的合併。不存在的標籤在作品的同一個交易裡建立，類別是設計師的類別（MVP 一律 `hair`）。
- **關聯服務**：選填；必須是自己的服務，否則 `SERVICE_NOT_FOUND`（404）。
- **封面**：`coverTimeMs` 0–120,000（`INVALID_COVER_TIME`）。轉檔完成後如果超過影片長度，改成影片長度減 1 秒（最少 0）。
- **檔案大小**：`sizeBytes` 1 byte 到 1 GiB（`VIDEO_TOO_LARGE`，413）。
- 不是設計師：`NOT_DESIGNER`（403）。設計師已隱藏（刪除中）也是 `NOT_DESIGNER`。

驗證錯誤都是 422，格式照現有的 problem。

### 請求大小上限

`handler` 加 middleware，請求本文超過 1 MiB 時回 413 `PAYLOAD_TOO_LARGE`（problem+json）。webhook 也適用。`/dev/video/uploads/` 不套用（影片本身走 tus）。

### API（都要登入，除了 webhook）

| 方法與路徑 | 內容 |
|---|---|
| `GET /v1/style-tags?category=hair&q=<文字>` | 最多 20 個標籤：`id`、`name`、`workCount`（已發布、沒有隱藏的作品數）。`q` 空白時依 `workCount`、名稱排序；有 `q` 時找名稱包含 `q`（正規化後比對）的，開頭相符的排前面 |
| `POST /v1/me/works` | 本文 `description?`、`tags`（文字陣列）、`serviceId?`、`coverTimeMs`、`sizeBytes`；201 回傳 `work` 和 `uploadUrl` |
| `DELETE /v1/me/works/{workId}` | 取消上傳，204（見狀態） |
| `GET /v1/me/works?cursor=` | 自己的全部作品（四種狀態），新的在前，每頁 30 個，回傳 `items`、`nextCursor?` |
| `GET /v1/designers/{userId}/works?cursor=` | 已發布、`owner_hidden_at` 是 NULL 的作品，格式同上 |
| `GET /v1/works/{workId}` | 已發布作品的詳細資料；其他狀態或找不到 → 404 `WORK_NOT_FOUND` |

作品的欄位：`id`、`status`、`description`、`tags`（`id`、`name`，依設計師填寫的順序）、`service?`（`id`、`name`、`price`、`priceIsStarting`、`durationMinutes?`）、`coverUrl?`、`playbackUrl?`（只有 `published` 才有）、`durationMs?`、`failureReason?`、`hiddenReason?`、`createdAt`、`publishedAt?`、`designer`（`userId`、`displayName`）。

`coverUrl` 用 `ThumbnailURL(videoID, coverTime)`，只有 `published` 才有：Cloudflare 的「需要簽章」也套用在縮圖上，簽章網址留到下一輪，所以已下架的作品也沒有封面。規格只新增，向下相容。

### 刪除帳號

- 照 `CLAUDE.md`「刪除中帳號的隱藏」：`work` 提供 `HideUser`、`UnhideUser`（設定或清除 `owner_hidden_at`）。`flow/account` 把傳給 `auth` 的函式改成依序呼叫 `designer` 和 `work` 的版本。
- 到期刪除時，`flow/account` 依依賴方向先呼叫 `work.DeleteUserData`：在 auth 的交易裡刪除作品，並用 `InsertTx` 為每支影片排一個 `work_delete_video` 工作；然後才是 `designer.DeleteUserData`。交易 commit 之後由 worker 呼叫 `Delete`，失敗由 River 重試；交易 rollback 時工作一起取消，作品和影片都還在。
- 設計師自己建立的標籤不刪（其他人可能也在用，標籤也沒有記錄建立者）。

## App

### 套件

`expo-image-picker`（選影片）、`expo-video`（播放、選封面）、`tus-js-client`（上傳）。`docs/android.md` 記下 Android 要另外處理的地方（Photo Picker、影片格式）。

### 路由與入口

- 首頁的設計師區塊加「上傳作品」，和「我的設計師頁」並列。自己的設計師頁的作品分頁也有「上傳作品」按鈕。
- `app/works/new.tsx`：上傳作品（畫布 M12）。
- `app/works/[id].tsx`：作品播放頁。

### 上傳作品

- **選影片**：用相簿選一支影片（iOS 匯出 H.264 1080p）。長度超過 120 秒、或不是直式，直接提示「影片要是 120 秒以內的直式影片」，不進入表單。
- **預覽和封面**（畫布 M12）：置中的 9:16 預覽就是選好的影片本身（`expo-video`，靜音、不重播），一開始停在封面那一格，中間有播放／暫停鍵，左下角標「封面 0:10」。預覽上方提示「拖曳進度條選封面，停在哪一格就用哪一格。」預覽下方是自己畫的全寬進度條（細軌道、accent 色的圓點），左邊是目前時間、右邊是影片長度。拖進度條時影片跟著跳到那一格；播放後暫停，停在哪一格也算。封面就是影片目前停的位置，預設第 1 秒（影片不到 1 秒時用 0）。上傳中進度條和播放鍵停用。「更換影片」在標題右邊，重新選。
- **作品描述**：多行輸入，最多 300 字。
- **風格標籤**：輸入框加建議清單。還沒輸入時顯示最常用的標籤；輸入時顯示相符的標籤和使用次數，最後一項是「新增「<輸入的文字>」」。已選的標籤顯示在上面，可以移除；顯示「已選 N 個，最多 5 個」。
- **關聯服務**（選填）：點了開 bottom sheet，列出自己的服務，也可以選「不關聯」。沒有服務時這一列不顯示。
- **發布作品**：底部一個按鈕（沒有「存草稿」）。按下後建立作品，拿到 `uploadUrl` 再用 tus 上傳（`uploadUrl` 選項、自動重試）。畫面顯示進度，上傳時不能編輯。上傳完成後回到自己的設計師頁的作品分頁。
- **錯誤**：建立失敗時，表單上顯示 server 的錯誤訊息。上傳重試用完時顯示「上傳沒有完成，請確認網路後再試一次」，按「再試一次」從斷掉的地方續傳。上傳中離開這個畫面時先確認「離開會取消上傳」，確定後取消 tus 上傳並呼叫 `DELETE /v1/me/works/{workId}`。

### 設計師頁的作品分頁

- 取代現在的空狀態：三欄、9:16 的封面格狀清單，往下捲動時載入下一頁。點一支開播放頁。
- 自己的頁面改用 `GET /v1/me/works`，卡片上標狀態：「處理中」（沒有封面，顯示轉圈）、「處理失敗」（顯示原因的白話文）、「已下架」（沒有封面，顯示原因）。這些卡片點了不開播放頁。有一小時內建立的「處理中」作品時每 5 秒重新整理一次，超過一小時的不再觸發重新整理（多半是 App 在上傳中被關掉，24 小時後會變成處理失敗）。
- 沒有作品時：別人的頁面「還沒有作品」；自己的頁面「這裡還沒有作品」加「上傳第一支作品」。

### 作品播放頁

- 全螢幕直式播放，自動播放、重播，點一下暫停或繼續。左上角返回。
- 下方疊加：設計師名字（點了開設計師頁）、描述、標籤、關聯服務的名稱和價格（價格格式沿用設計師頁的）。
- 找不到作品（404）：顯示「這支作品已經看不到了」。

## 驗證

- server：`make test` 涵蓋上面每一條驗證、狀態流轉、webhook 簽章、重複 webhook、對帳（補上漏掉的完成和失敗、還在處理、影片不存在）、逾時、下架和恢復、刪除帳號、請求大小上限；`localvideo` 用一支小的測試影片跑一次完整流程（有 ffmpeg 時）。
- Cloudflare（手動，用開發帳號）：`VIDEO_HOST=cloudflare` 加上 Quick Tunnel，用 `make stream-webhook` 設定 webhook，在模擬器上傳一支影片，確認 webhook 把作品變成已發布、能播放、看得到封面；再關掉 tunnel 上傳一支，確認對帳工作會把它補成已發布。PR 附截圖。
- App：Jest 涵蓋上傳表單、標籤建議、作品分頁的各種狀態、播放頁。
- 模擬器（`VIDEO_HOST=local`）：上傳一支直式影片 → 處理中 → 已發布 → 出現在設計師頁 → 播放；上傳中斷網路後恢復會續傳；`make work-hide` 後顧客看不到、設計師看到原因。PR 附截圖。

## 留給實作者

- Cloudflare API 的細節（`expiry` 的格式和上限、影片物件的其他欄位）照官方文件，有疑問時在程式註解寫出依據的文件網址。webhook 的限制和本機測試：https://developers.cloudflare.com/stream/manage-video-library/using-webhooks/、https://developers.cloudflare.com/stream/examples/test-webhooks-locally/。
- 初始標籤的完整清單。
- `failureReason` 對應的白話文。

以下是寫設計文件時由我（Claude）決定、沒有和使用者逐一確認的地方：取消上傳的 `DELETE` 端點、下架走 `flow/enforcement` 和 `moderation_actions`、已下架作品不給封面、處理中作品超過一小時停止自動重新整理。
