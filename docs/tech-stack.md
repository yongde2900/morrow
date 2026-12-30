# Morrow 技術選型與架構決策

> 美業短影音平台：設計師和店家用短影音推廣服務，顧客快速找到喜歡的風格並預約。
> 核心理念：遇見更好的自己。iOS 先上架，Android 之後推出。
>
> 最後更新：2026-12-12

---

## 1. 決策總覽

| 層 | 選擇 |
|---|---|
| App | Expo（React Native）+ TypeScript |
| API 風格 | 標準 REST + JSON |
| API 合約 | `api/openapi.yaml`（先寫規格）→ oapi-codegen（Go）+ orval（TS） |
| 後端 | Go + chi + bun |
| 資料庫 | Postgres + PostGIS + pgvector |
| 快取／Session | Redis |
| 背景工作 | River（Postgres 佇列） |
| 搜尋 | Meilisearch |
| 影片 | Cloudflare Stream |
| 圖片 | Cloudflare Images 或 R2 |
| 部署 | GCP Cloud Run + Cloud SQL（asia-east1 台灣） |
| Repo | monorepo（pnpm workspace + Go module） |
| CI | GitHub Actions（後端、API 檢查）+ EAS（App 打包與送審） |

---

## 2. Repo 結構

```
morrow/
├── api/
│   └── openapi.yaml          # 唯一的 API 合約，兩端程式碼都從這裡產生
├── apps/
│   ├── mobile/               # Expo App
│   │   ├── src/
│   │   │   ├── app/          # expo-router 頁面
│   │   │   ├── features/     # 依領域分的功能
│   │   │   ├── ui/           # 共用 UI 元件和設計 token
│   │   │   ├── api/gen/      # orval 產生，不要手改
│   │   │   └── lib/
│   │   └── app.json
│   └── web/                  # 管理後台（MVP）；之後：官網、設計師網頁後台
├── server/
│   ├── cmd/
│   │   ├── apisrv/           # REST API
│   │   ├── worker/           # River 背景工作
│   │   └── dbmigrate/
│   ├── internal/
│   │   ├── api/gen/          # oapi-codegen 產生，不要手改
│   │   ├── handler/          # 實作產生的 API 介面
│   │   ├── apperr/           # 共用錯誤型別
│   │   ├── domain/<領域>/    # auth、designer、shop、work、social、moderation
│   │   ├── flow/<流程>/      # account、enforcement
│   │   └── platform/         # db、redis、cloudflare、river
│   └── db/                   # migration
├── docs/
├── CLAUDE.md                 # agent 開發規則
├── package.json              # pnpm workspace root
├── pnpm-workspace.yaml
└── Makefile                  # make gen：重新產生兩端程式碼
```

分層規則見根目錄 `CLAUDE.md`。

---

## 3. API 規範

### 3.1 合約與程式碼產生
- `api/openapi.yaml` 是唯一的 API 定義，**先改規格，再改程式碼**。
- Go：oapi-codegen 使用 **strict server + chi**，handler 只要實作產生的 interface。
- TS：orval 產生 **TanStack Query hooks** 和 **zod schema**。
- `make gen` 一次重新產生兩端。產生的程式碼要 commit，但不要手改。

### 3.2 CI 檢查
1. 重新執行 `make gen`，再跑 `git diff --exit-code`，確認產生的程式碼是最新的。
2. 用 **oasdiff** 檢查和 main 分支相比是否有破壞性變更，有就讓 CI 失敗（response 的 enum 加值只列成警告，見 `api/oasdiff-levels.txt`）。

### 3.3 規範
| 項目 | 規則 |
|---|---|
| 路徑 | `/v1/...`；資源用複數名詞，例如 `/v1/designers/{id}/works` |
| 欄位命名 | `camelCase` |
| 時間 | RFC 3339 UTC。預約另外記錄店家的時區 |
| 金額 | 整數，新台幣，單位為元 |
| ID | 字串型別（之後要換 ID 格式也不會影響 App） |
| 分頁 | cursor：`?cursor=xxx&limit=20`，回傳 `{ items, nextCursor }` |
| 錯誤 | RFC 9457 `application/problem+json`，加上自訂的 `code` 欄位。`type` 固定 `about:blank`，錯誤種類看 `code`，`title` 是給人看的中文說明 |
| 冪等性 | 預約、付款等寫入 API 支援 `Idempotency-Key` header |
| 認證 | `Authorization: Bearer <token>` |

錯誤範例：

```json
{
  "type": "about:blank",
  "title": "這個 email 已經註冊過",
  "status": 409,
  "code": "EMAIL_TAKEN"
}
```

App 依照 `code` 顯示對應的中文訊息，不直接顯示 `title`。`code` 可能的值列在 `api/openapi.yaml` 的 `ProblemCode`。

### 3.4 相容性（App 舊版本會長期存在）
- 只新增欄位，**不改名、不刪除**；新增的參數一律設為選填。
- 回應裡出現 App 不認得的 enum 值時，App 要有預設的處理方式。
- 真的要大改時，開新的 endpoint 或 `/v2`。
- 提供 `GET /v1/app/config`，回傳最低支援版本。App 啟動時檢查，版本太舊就要求更新。

---

## 4. 認證

- **登入方式**：MVP 第一步是 email + 密碼（2026-12-09 決定，email 驗證和忘記密碼在接上寄信服務時加入）；之後加 Sign in with Apple、LINE Login。只要提供第三方登入，就必須同時提供 Apple 登入。手機 OTP 目前不做。
- **Token**：不透明 token，session 存在 Redis。
  - 登出、封鎖、刪除帳號時，直接刪除 session，馬上失效。
  - 設定有效期限，每次使用時自動延長。
- **Session 存法**：token 是 `<user id>.<secret>`，App 當成不透明字串。Redis 每個使用者一個 Hash（`user_sessions:<user id>`），field 是 `secret` 的 SHA-256，每個 field 各自 30 天到期；撤銷全部 session 只要刪掉這個 Hash。
- **Redis 資料可能遺失**：Redis 不開持久化。session、取消憑證、登入失敗計數遺失時，結果分別是登出、重新登入取得新憑證、次數歸零。必須保留的資料放 Postgres。
- **Redis 版本**：需要 8.0 以上（session 用 `HSETEX`、`HGETEX`），部署時選擇的 Redis 服務要符合。
- **刪除帳號**：申請後帳號保留 14 天，期間重新登入可以取消，期滿後由背景工作永久刪除。
  - 刪除中的帳號對其他人隱藏：顯示使用者內容的領域在自己的表存隱藏狀態（目前還沒有顯示其他使用者資料的畫面，所以尚未建立欄位）。
- **App 端**：token 存在 `expo-secure-store`（iOS Keychain），不要存 AsyncStorage 或 MMKV。
- **角色**：一個帳號可以同時是顧客和設計師。設計師身分要另外驗證，驗證通過後才能上傳作品。
  - 設計師驗證：在 App 內填表申請（姓名、任職店家、IG 等），由管理員在管理後台人工審核。
  - 管理員：只能登入管理後台，負責審核設計師申請、管理店家、審核影片、處理檢舉。

---

## 5. 後端

| 用途 | 選擇 | 備註 |
|---|---|---|
| HTTP | chi + oapi-codegen strict server | |
| 請求驗證 | kin-openapi 的 OpenAPI 驗證 middleware | 依照規格驗證請求 |
| ORM | bun | PostGIS 和 pgvector 的查詢直接寫原生 SQL |
| Migration | bun migrate | `YYYYMMDDHHMMSS_name.tx.up.sql` / `.tx.down.sql` 成對，在交易裡執行 |
| 背景工作 | River | 轉檔 webhook、審核、產生 embedding、推播。可以和資料寫入放在同一個交易 |
| 搜尋 | Meilisearch | 設計師、店家、作品；支援中文斷詞 |
| 設定 | 環境變數，或 Secret Manager | |
| 觀測 | OpenTelemetry + Sentry | |

### 主要資料模型（以設計師為主帳號）
- `user`：登入身分
- `designer`：設計師檔案，作品、服務都屬於設計師；包含聯繫方式（LINE、Instagram、電話、外部預約連結，皆為選填）
- `designer_application`：設計師身分申請，由管理員審核
- `shop`：店家（MVP 由管理員建立和維護）
- `shop_membership`：設計師和店家的關聯（任職期間、職稱），MVP 由管理員設定；店家頁彙整所屬設計師的內容
- `work`：作品（影片）。狀態：`processing` / `failed` / `draft` / `published` / `hidden`。公開可見＝`published` 且 `unlisted_at`、`owner_hidden_at` 都是空；`unlisted_at` 是設計師自己下架、`pinned_at` 是置頂。`draft` 是草稿：和 `processing` 一樣轉檔，轉檔完成不審核，設計師發布時回到 `processing` 走審核。`pending_review` 在接自動審核時加入
- `service`：服務價目
- `work_like`、`work_save`、`designer_follow`：按讚、收藏、追蹤
- `comment`：作品留言（單層，不能回覆特定留言）
- `report`、`user_block`、`video_review`、`banned_word`：內容審核
- 之後才做：`booking`（預約）、`review`（評價）

---

## 6. App

| 用途 | 套件 |
|---|---|
| 框架 | Expo + TypeScript |
| 路由 | expo-router |
| 伺服器資料 | TanStack Query（orval 產生的 hooks） |
| 本機狀態 | Zustand |
| 表單 | react-hook-form + zod（schema 由 orval 產生） |
| 樣式 | NativeWind（色票定義成 Tailwind 主題） |
| 列表 | FlashList |
| 影片播放 | expo-video（HLS） |
| 圖片 | expo-image |
| 動畫、手勢 | Reanimated + Gesture Handler |
| 底部彈出選單 | @gorhom/bottom-sheet |
| 本機儲存 | react-native-mmkv（偏好設定） |
| 敏感資料 | expo-secure-store |
| 影片上傳 | Cloudflare Direct Creator Upload + tus（可以斷點續傳） |
| 推播 | expo-notifications |
| 建置 | EAS Build / Submit / Update |
| 測試 | Jest + React Native Testing Library；E2E 用 Maestro |
| Lint | ESLint + Prettier，或 Biome |

### 設計色票
| Token | 色碼 |
|---|---|
| accent | `#D6336C` |
| ink | `#2B1B24` |
| muted | `#6E5763` |
| ground | `#FFF7F8` |
| surface / onAccent | `#FFFFFF` |
| onDarkMuted | `#F3E6EC`（深色影片底上的次要文字） |
| onDarkInactive | `#C9B6BF`（首頁分頁列未選取的圖示和文字（分頁列透明，底下是影片）） |
| border | `#EBD5DD`（輸入框、按鈕外框） |
| divider | `#F0E1E6`（分隔線、卡片外框） |
| chip | `#FFF0F4` |
| avatar | `#F6D6DF`（頭像底色） |
| draftChip | `#F2ECEF`（草稿標籤底色，字色同 muted） |
| error | `#B4234F`（錯誤文字；accent 在 ground 上對比不足 4.5:1） |

程式碼中的定義：`apps/mobile/src/ui/theme.ts`（兩邊要一致）。

字型：Noto Sans TC；品牌字樣「Morrow」使用 DM Serif Display。

### 環境
`app.config.ts` 搭配 EAS 環境變數，分成 `development` / `preview` / `production` 三種環境，各自使用不同的 API 網址和 bundle identifier。

### 短影音流的效能要求
- 只播放畫面上的那一支影片，預載下一支。
- 滑走的播放器要釋放，同時存在的播放器數量要有上限。
- 影片底下先顯示縮圖，第一幀出來後再淡入，滑動時不能出現黑畫面。
- 影片流畫面要在 iPhone 實機的 Release 版本上測過才算完成：滑動流暢不掉幀、預載過的影片停下來馬上開始播、連續滑 100 支記憶體不會一直上升也不會閃退。

---

## 7. 第三方服務

| 用途 | 服務 | 階段 | 隱私權政策要寫 |
|---|---|---|---|
| 影片託管、轉檔、傳送 | Cloudflare Stream | MVP | ✅ |
| 圖片 | Cloudflare Images 或 R2 | MVP | ✅ |
| 登入 | Sign in with Apple、LINE Login | MVP | ✅ |
| 簡訊 OTP | 三竹簡訊或 Every8d；Twilio 備用 | 目前不做（§4） | ✅ |
| 推播 | Expo Notifications（APNs / FCM） | MVP | ✅ |
| 地圖、地點 | Apple 地圖、Google Places | MVP | ✅ |
| 當機回報 | Sentry | MVP | ✅ |
| 寄信 | Resend 或 Amazon SES | MVP | ✅ |
| 行為分析、A/B 測試 | PostHog | 上架後 | ✅ |
| 金流（訂金） | TapPay 或綠界 | 第二階段 | ✅ |
| 設計師付費方案 | 網頁販售；或 IAP + RevenueCat | 有付費功能時 | ✅ |
| 自動內容審核 | AWS Rekognition（抽畫面） | MVP（上架前） | ✅ |
| 文字 embedding | bge-m3 自己架，或外部 API | 第二階段 | 用外部 API 才需要 |

### Cloudflare Stream 注意事項
- 草稿、審核中、已下架的影片，要開啟「需要簽章才能播放」（Signed URL）。
- 刪除作品或帳號時，後端要呼叫 Cloudflare API，真的把影片刪掉。
- 一次性上傳網址要設定到期時間和影片長度上限（例如 60 秒）。
- 轉檔完成的 webhook 要驗證簽章。
- 用縮圖網址加時間參數取得關鍵幀，同時給內容審核和推薦系統使用。

---

## 8. 推薦系統

| 階段 | 做法 |
|---|---|
| MVP | 冷啟動用註冊時挑選的風格偏好，加上依熱度和距離排序 |
| 第二階段 | 用 SigLIP 對關鍵幀產生影片 embedding，再加上描述文字的 embedding，存進 pgvector（HNSW）。使用者向量是近期互動的加權平均，越早的互動權重越低。多路召回，用 MMR 增加多樣性，保留約 10% 的探索比例 |
| 第三階段 | 雙塔模型（two-tower model） |

評估：離線看 Recall@K；線上用 PostHog 做 A/B 測試，看觀看時長和轉換率（MVP 看點擊設計師聯繫方式的比例，有預約功能後改看預約轉換率）。

---

## 9. 上架合規重點

### 兩個平台都要
- App 內可以刪除帳號（Google Play 另外要提供網頁版的刪除方式）。
- 使用者產生的內容：要有過濾、檢舉、封鎖機制、使用條款，以及聯絡方式。
- 隱私權政策要列出第三方服務，並寫明資料可能在境外處理。
- 審核說明要如實描述審核方式。有用自動化審核就寫出來，不能標示成人工審核。
- 提供顧客和設計師兩種示範帳號給審核人員。

### Apple
- 實體服務（美業預約）不需要走 IAP；在 App 內販售數位功能則一定要用 IAP。
- 填寫隱私標籤、`PrivacyInfo.xcprivacy`、Info.plist 的權限說明，以及 `ITSAppUsesNonExemptEncryption`。

### Google Play
- 個人開發者帳號需要 12 位測試者連續測試 14 天；組織帳號不用。
- 填寫資料安全性表單、內容分級（IARC）、目標年齡層。
- 使用 Photo Picker；上傳 AAB，並啟用 Play App Signing。

---

## 10. 開發順序

依依賴關係排序（2026-12-17 重排）：每一項只排在它依賴的項目之後；沒有依賴關係的項目，先後依「先做擋住最多功能的」排。「依賴」欄是編號。每個功能都先改 `openapi.yaml`，再實作兩端。

| # | 功能 | 依賴 | 狀態 |
|---|---|---|---|
| 1 | 建立 repo：monorepo、`make gen`、CI（產生程式碼檢查 + oasdiff） | — | 已完成 |
| 2 | Postgres、Redis 基礎設施 | 1 | 已完成 |
| 3 | email + 密碼的註冊、登入、登出 | 2 | 已完成 |
| 4 | 設計師申請（管理後台完成前用指令審核） | 3 | 已完成 |
| 5 | 刪除帳號（14 天緩衝） | 3 | 已完成 |
| 6 | 服務暫時無法使用的畫面（M8） | 1 | 已完成 |
| 7 | 設計師頁：聯繫方式、服務價目 | 4 | 已完成 |
| 8 | 作品上傳與發布：作品分頁、作品播放頁、指令下架 | 7 | 已完成 |
| 9 | 影片流：上下滑播放，「推薦」先依發布時間排序，可以進入設計師頁 | 7、8 | 已完成 |
| 10 | 「我的」頁、設定頁、正式的首頁導覽（取代暫時的首頁，把申請設計師、刪除帳號的入口搬過去） | 4、5、7、9 | 已完成 |
| 11a | 簽章網址：設計師看得到自己已下架作品的封面，也能播放 | 8 | 已完成 |
| 11b | 作品管理頁（畫布 D4）：清單和篩選、設計師自己下架／重新上架（和管理員下架分開）、刪除、置頂 | 11a | 已完成 |
| 11c | 編輯作品：描述、標籤、服務、封面 | 8 | 已完成 |
| 11d | 草稿：上傳時存草稿、草稿預覽、草稿發布 | 11a | 已完成 |
| 11e | 影片公開狀態的對齊不並行：同一支作品的 `work_sync_visibility` 工作一次只跑一個（River 的 unique 選項或 advisory lock），避免較慢的 `SetPublic` 蓋掉較新的結果（2026-12-29 定期審查提出） | 8 | 已完成 |
| 12 | 店家頁：管理員用指令維護店家和任職關係，店家有位置 | 7、8 | |
| 13 | 頭像（圖片上傳，Cloudflare Images 或 R2） | 7 | |
| 14 | 風格偏好（註冊後挑選，用作品的風格標籤） | 3、8 | |
| 15 | 追蹤設計師 | 7 | |
| 16 | 「追蹤中」影片流（依時間排序） | 9、15 | |
| 17 | 按讚、收藏 | 9 | |
| 18 | 留言（單層，設計師可以刪除自己作品下的留言） | 9 | |
| 19 | 推薦排序：風格偏好 + 熱度 + 距離（§8 的 MVP） | 9、12、14、17 | |
| 20 | 附近地點 | 12 | |
| 21 | 搜尋（Meilisearch：設計師、店家、作品） | 7、8、12 | |
| 22 | 分享按鈕（deep link） | 7 | |
| 23 | 推播通知 | 15、17、18 | |
| 24 | 檢舉（作品、留言、使用者） | 8、18 | |
| 25 | 封鎖 | 9、18 | |
| 26 | 禁用詞過濾（作品描述、留言） | 8、18 | |
| 27 | 自動審核作品：在「審核作品」工作接 Rekognition 抽畫面，被標記的進入 `pending_review`，管理後台完成前用指令處理（Apple 審核指南 1.2 要求發布前過濾） | 8 | |
| 28 | 寄信服務，email 驗證、忘記密碼 | 3 | |
| 29 | 管理後台（`apps/web`）：審核設計師申請、管理店家和任職關係、審核影片、處理檢舉 | 4、8、12、24、27 | |
| 30 | 正式部署：Cloud Run、Cloud SQL、Redis（8.0 以上）、EAS 三個環境 | — | |
| 31 | 觀測：Sentry、OpenTelemetry，帳號持續刪除失敗的告警 | 30 | |
| 32 | 啟動畫面：打開 App 先顯示 logo 和 slogan，等首頁第一支影片可以播（或逾時）才淡出到首頁，不讓使用者先看到還沒載好的播放器（2026-12-18 實機測試提出；logo 和 slogan 先在畫布上設計） | 9 | |
| 33 | 上架準備：Sign in with Apple、LINE Login，隱私權政策、使用條款、示範帳號、隱私標籤、TestFlight | 全部 | |

- #11 依使用者決定（2026-12-24）拆成 11a–11d 四輪，見 docs/superpowers/specs/2026-12-24-signed-urls-design.md。

- 第三方登入排在上架準備（2026-12-12 決定：只有 email + 密碼也能開發和測試，第三方登入需要的開發者帳號和 `bundleIdentifier` 等上架準備時才設定）。
- #30 正式部署不依賴其他功能，需要在雲端測試（例如影片流的實機 Release 測試）時可以提前。
- 刪除帳號的 `AccountPurge` 單次時限（30 分鐘）：#8 把刪除影片改成交易 commit 之後排 River 工作，purge 本身不呼叫 Cloudflare，維持 30 分鐘。

**上架後**：App 關掉之後續傳上傳（依賴 8）、PostHog（依賴 30）。

**不做**：合併重複風格標籤的指令、作品的 Before / After 對比。

**Android**：Google Play 要求的網頁版刪除帳號等 Android 才需要的項目，見 `docs/android.md`。

### MVP 範圍決策（2026-12-09）
| 項目 | 決定 |
|---|---|
| 預約 | 不做預約流程。設計師頁提供聯繫方式（LINE、Instagram、電話、外部預約連結），顧客自己聯絡 |
| 評價 | 不做 |
| 店家 | 不做店家帳號，店家資料和任職關係由管理員手動維護 |
| 設計師驗證 | App 內填表申請，管理員人工審核 |
| 社群互動 | 按讚、收藏、追蹤、留言都做；留言只有單層 |
| 追蹤 | 首頁切換「推薦」和「追蹤中」，追蹤中依時間排序 |
| 管理後台 | 簡單的網頁後台，只有管理員能登入 |
| 私訊 | 不做，顧客透過設計師的聯繫方式聯絡 |

---

## 11. 考慮過但沒有採用的方案

| 方案 | 沒有採用的原因 |
|---|---|
| Connect RPC | 改用標準 REST，比較通用，第三方串接也比較容易 |
| Flutter | iOS 原生質感要自己顧；Connect/REST 生態的整合比較少；Dart 無法延伸到網頁 |
| 純 React Native CLI | 升級和 iOS 打包都要自己處理；Expo 用 prebuild 一樣能改原生程式碼 |
| Swift 原生 | Android 要再寫一套 |
| GraphQL | 以目前的規模來說太複雜 |
| tygo（只同步型別） | API 路徑和參數還是要手寫，容易對不上 |
| JWT | 撤銷 token 比較麻煩；不透明 token + Redis 比較簡單 |
