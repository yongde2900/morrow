# 設計師頁（M3）、聯繫方式與服務項目

> 日期：2026-12-12
> 狀態：設計確定

開發順序 2.2 的第一輪（`docs/tech-stack.md` §10）。兩端都要改：先 server PR，合併後再 App PR。畫面：[Morrow App 介面設計](https://claude.ai/artifact/TGh3UM5pq6hdryEefizz8E) 的 M3 設計師頁、M9 編輯聯繫方式、M10 服務項目、M11 編輯服務。

## 為什麼

MVP 不做預約，顧客看完設計師的作品後，要能在設計師頁看到價格、直接聯繫設計師（`docs/tech-stack.md` MVP 範圍決策）。現在設計師核准後只有名字、Instagram 和擅長項目，沒有地方填聯繫方式和服務價目，也沒有設計師頁。

## 範圍

| 這一輪做 | 先不做（等誰） |
|---|---|
| 設計師編輯聯繫方式：LINE ID、Instagram、電話、外部預約連結，都選填 | 頭像照片（圖片上傳）：先顯示名字第一個字 |
| 設計師編輯服務項目：新增、修改、刪除、排序 | 「任職於」、職稱、同店設計師（下一輪店家頁） |
| M3：名字、擅長項目、作品分頁（空狀態）、服務價目分頁、底部聯繫列 | 追蹤按鈕（影片流或 2.4） |
| 首頁設計師入口改成「我的設計師頁」 | 作品分頁內容（2.3） |
| 刪除中帳號的設計師頁隱藏（`designers.hidden_at`） | 顧客從影片流、搜尋進入別人的設計師頁（之後的輪次） |
| 使用者輸入文字的零寬字元處理（designer 領域） | 分享按鈕的功能（畫面保留，這輪不做） |

## 做法的選擇

價格標法（使用者選 B）：

| 做法 | 取捨 |
|---|---|
| A. 固定價格 | 最簡單，「長髮另計」無法表達 |
| **B. 價格 + 「起」（採用）** | 符合美髮、美睫常見標法，只多一個勾選 |
| C. 價格區間 | 最彈性，但多填一個數字、顧客難比價 |

編輯畫面（使用者決定）：聯繫方式（M9）和服務項目（M10）分成兩頁；單一服務在 M11 編輯。

## Server

### 資料

`designers` 新增欄位（同一個 migration）：

| 欄位 | 型別 | 說明 |
|---|---|---|
| `line_id` | `text` NULL | 存小寫；可以 `@` 開頭（LINE 官方帳號） |
| `phone` | `text` NULL | 存正規化後的值（見驗證） |
| `booking_url` | `text` NULL | |
| `hidden_at` | `timestamptz` NULL | 刪除中帳號隱藏 |

`instagram` 已經存在（核准時從申請帶入），這輪開放修改。

新表 `designer_services`：

| 欄位 | 型別 | 說明 |
|---|---|---|
| `id` | `uuid` PK | |
| `designer_id` | `uuid` NOT NULL，FK `designers(user_id)` `ON DELETE CASCADE` | 同一個領域、離開設計師就沒意義 |
| `name` | `text` NOT NULL | |
| `duration_minutes` | `integer` NULL | |
| `price` | `integer` NOT NULL | 新台幣整數 |
| `price_is_starting` | `boolean` NOT NULL | true 顯示「起」 |
| `position` | `integer` NOT NULL | 由小到大排序 |
| `created_at`、`updated_at` | `timestamptz` NOT NULL | |

索引 `designer_services (designer_id, position)`（也滿足外鍵要有索引的規則）。

### 驗證

先做文字正規化，再驗證：
- **文字正規化**（`textutil.Normalize`，用在服務名稱、聯繫方式四個欄位，以及既有的申請姓名、店家名稱）：移除零寬字元（U+200B–U+200D、U+2060、U+FEFF），去掉頭尾空白；含其他控制字元（Unicode Cc）時視為格式錯誤；長度以字元（rune）計。這是 2.2 開始前待處理的「零寬字元」。它和領域無關，放在共用 package `server/internal/textutil`，之後留言等其他領域直接使用。
- **LINE ID**：去掉頭尾空白、轉小寫；`^@?[a-z0-9._-]{4,20}$`。錯誤 `INVALID_LINE_ID`。
- **Instagram**：沿用申請的規則（可以 `@` 開頭，存的時候去掉）。錯誤 `INVALID_INSTAGRAM`。
- **電話**：移除空白和 `-`；`^\+?[0-9]{8,15}$`。存移除後的值。錯誤 `INVALID_PHONE`。
- **外部預約連結**：`https://` 開頭、有主機名稱、最多 500 字元。錯誤 `INVALID_BOOKING_URL`。
- 聯繫方式的欄位送空字串或不送 = 清除（存 NULL）。
- **服務名稱** 1–40 字（`INVALID_SERVICE_NAME`）；**時間** 5–600 分鐘或不填（`INVALID_SERVICE_DURATION`）；**價格** 0–1,000,000（`INVALID_SERVICE_PRICE`）。
- 每位設計師最多 **30** 個服務（`TOO_MANY_SERVICES`，409）。
- 不是設計師的人呼叫編輯 API：`NOT_DESIGNER`（403）。編輯不是自己的服務或不存在：`SERVICE_NOT_FOUND`（404）。

驗證錯誤都是 422，回應格式照現有的 problem（`type` 為 `about:blank`）。

### API（都要登入）

| 方法與路徑 | 內容 |
|---|---|
| `GET /v1/designers/{userId}` | 設計師頁：`userId`、`displayName`、`skills`、`instagram`、`lineId`、`phone`、`bookingUrl`（沒填的欄位不出現）、`services`（依 `position`）。不是設計師或已隱藏 → 404 `DESIGNER_NOT_FOUND` |
| `PUT /v1/me/designer/contact` | 本文 `lineId`、`instagram`、`phone`、`bookingUrl`（都選填），整組取代；回傳更新後的聯繫方式 |
| `POST /v1/me/designer/services` | 本文 `name`、`durationMinutes?`、`price`、`priceIsStarting`；加在最後；201 回傳服務 |
| `PUT /v1/me/designer/services/{serviceId}` | 同上欄位，整筆取代；回傳服務 |
| `DELETE /v1/me/designer/services/{serviceId}` | 204 |
| `PUT /v1/me/designer/services/order` | 本文 `serviceIds`：必須剛好是自己全部服務的 id（不多不少、不重複），否則 422 `INVALID_SERVICE_ORDER`；回傳排序後的清單 |

規格只新增，向下相容。

### 刪除中帳號的隱藏

照 `CLAUDE.md`「刪除中帳號的隱藏」：designer 提供 `HideUser(ctx, userID)`、`UnhideUser(ctx, userID)`（設定或清除 `hidden_at`，不是設計師時什麼都不做），`flow/account` 把目前的空函式 `hide`、`unhide` 換成它們。`GET /v1/designers/{userId}` 只看 `hidden_at`，不 JOIN `users`。

## App

### 路由與入口

| 路由 | 畫面 |
|---|---|
| `app/designers/[id].tsx` | M3 設計師頁（保護路由內） |
| `app/designer/contact.tsx` | M9 編輯聯繫方式 |
| `app/designer/services.tsx` | M10 服務項目；M11 是這一頁裡從底部滑出的面板，不是另一個路由 |

- 首頁 `DesignerEntry`：設計師原本顯示灰字「你已經是設計師」，改成「我的設計師頁」按鈕，開 `/designers/<自己的 id>`。
- `CLAUDE.md`「介面設計」的 MVP 補充畫面範圍從 M1–M8 改成 M1–M11（App PR）。
- M11 不用原生 modal：原生 modal 會蓋住 M8（`app/_layout.tsx` 的註解）。用畫面內的面板（Reanimated 動畫）。

### M3 設計師頁

照畫布 M3，這輪的差異：
- 頭像：圓形，顯示 `displayName` 第一個字。
- 名字下方一行：擅長項目（美髮、美甲…，用 `·` 分隔）。沒有「任職於」和同店設計師。
- 頂端標題列顯示 `@instagram`（沒填就顯示名字）；右上角分享按鈕這輪不放。
- 沒有追蹤按鈕。
- 分頁「作品」「服務價目」，預設「作品」。作品分頁顯示「還沒有作品」。
- 服務價目卡片：名稱；下一行「約 150 分鐘 · NT$ 3,200 起」（沒填時間就只有價格；價格千分位）。沒有服務時顯示「還沒有服務項目」。
- 底部聯繫列「聯繫 {名字} 預約」，只顯示有填的按鈕，順序 LINE、IG、電話、連結：
  - LINE：`@` 開頭開 `https://line.me/R/ti/p/@{id}`，否則 `https://line.me/ti/p/~{id}`
  - IG：`https://instagram.com/{handle}`
  - 電話：`tel:{phone}`
  - 連結：用 `expo-web-browser` 開
  - 一個都沒填時，顧客看不到聯繫列。
- **自己的頁面**（`id` 等於目前使用者）：
  - 服務價目分頁頂端加「管理服務項目」→ M10。
  - 聯繫列標題旁加「編輯」→ M9；一個都沒填時仍顯示聯繫列，內容是「還沒有聯繫方式」和「編輯」。
- 找不到（404）：顯示「找不到這位設計師」和返回。

### M9 編輯聯繫方式

照畫布：四個欄位帶入目前的值，底部「儲存」。成功後回到 M3 並更新資料。欄位錯誤顯示在該欄下方，文案：
- `INVALID_LINE_ID`：「LINE ID 格式不正確」
- `INVALID_INSTAGRAM`：「Instagram 帳號只能有英文、數字、底線和句點，最多 30 個字」（沿用申請表單 M5 的訊息）
- `INVALID_PHONE`：「電話格式不正確」
- `INVALID_BOOKING_URL`：「請輸入 https:// 開頭的網址」

App 端先做同樣的格式檢查再送出。

### M10 服務項目、M11 編輯服務

- M10 照畫布：卡片清單，點卡片開 M11 編輯；「新增服務」開空白的 M11（沒有刪除）。
- 排序：按住右側把手拖曳，放開時送 `PUT .../services/order`；失敗時回到原本的順序並顯示錯誤。每張卡片提供無障礙動作「上移」「下移」，效果相同。拖曳到清單上緣或下緣時，清單自動捲動。
- M11 欄位：服務名稱、時間（分鐘，選填）、價格（NT$）、「價格會依髮長或狀況增加，顯示為『起』」；「儲存」；編輯時有「刪除這個服務」（先確認「要刪除這個服務嗎？」）。
- 錯誤文案：
  - `INVALID_SERVICE_NAME`：「服務名稱需要 1 到 40 個字」
  - `INVALID_SERVICE_DURATION`：「時間需要 5 到 600 分鐘」
  - `INVALID_SERVICE_PRICE`：「價格需要 0 到 1,000,000」
  - `TOO_MANY_SERVICES`：「最多 30 個服務項目」
- 30 個時「新增服務」停用並顯示「最多 30 個服務項目」。

## 驗證

- Server：service／store 用真的 Postgres；handler 用 httptest。涵蓋每個驗證規則、零寬字元、30 個上限、排序集合不符、編輯別人的服務、非設計師、隱藏後 404、取消刪除後恢復。
- App：元件測試（M3 自己和別人的頁面、聯繫列只顯示有填的、價格格式、M9 錯誤、M10 排序失敗回復、M11 新增／編輯／刪除）；整合測試走真的路由（首頁 → 我的設計師頁 → 編輯聯繫方式 → 回到 M3 看到更新）。
- 模擬器截圖：M3（自己、有資料）、M3 服務價目分頁、M9、M10、M11、聯繫按鈕開啟的連結。

## 留給實作者

- 拖曳排序的實作：優先用已安裝的 Reanimated 和 Gesture Handler；需要套件時，必須支援 Reanimated 4。
- 千分位格式化的寫法。
