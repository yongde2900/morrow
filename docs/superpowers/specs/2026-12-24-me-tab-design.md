# 「我的」頁、設定頁、暱稱

> 日期：2026-12-24
> 狀態：設計確定

開發順序 #10（`docs/tech-stack.md` §10）。兩端都要改：先 server PR（分支 `feat/me-tab`），CI 通過後從 server 分支開 `feat/me-tab-app` 做 App PR。畫面：[Morrow App 介面設計](https://claude.ai/artifact/TGh3UM5pq6hdryEefizz8E) 的「06 我的」（刪減後）；設定頁畫布上沒有，照 M9 編輯聯繫方式的列表樣式。

## 為什麼

「我的」分頁現在是暫時的畫面：一行 email、設計師入口按鈕、登出和刪除帳號按鈕。這一輪照畫布 06 做正式的「我的」頁，加上設定頁，把登出、刪除帳號搬進設定頁。

畫布 06 頂部顯示使用者的名字，但帳號只有 email。這一輪加上暱稱：註冊時填、設定頁可以改，之後的留言（#18）等需要顯示名字的地方也用它。

## 範圍

| 這一輪做 | 先不做（等哪一項） |
|---|---|
| 暱稱：註冊時填、設定頁修改；既有帳號用 email 的 @ 前面那段當預設值 | — |
| 「我的」頁：頭像位置顯示暱稱第一個字、暱稱、「加入 Morrow 第 N 天」、設計師入口 | 頭像圖片（#13）、我的風格（#14）、收藏／喜歡分頁（#17）、城市（沒有資料來源）、下一個預約和預約紀錄（不在 MVP） |
| 設定頁：暱稱、email（只顯示）、登出、刪除帳號、App 版本號 | 隱私權政策、使用條款（#33） |
| 底部分頁列維持 #9 的「首頁」「我的」 | 「探索」分頁（#20、#21） |

暱稱和設計師的 `displayName` 各自獨立：「我的」頁一律顯示暱稱，設計師頁和影片流繼續顯示 `displayName`，改暱稱不影響設計師頁。

## 做法的選擇

修改暱稱的 API：

| 做法 | 取捨 |
|---|---|
| **A. `PATCH /v1/me`（採用）** | 個人資料欄位放在 `User` 上，直接更新「我」，和 `GET /v1/me` 對應；之後加個人資料欄位放進同一個 body |
| B. `PUT /v1/me/nickname` | 很直接，但每加一個欄位就要多一個 endpoint，而且暱稱不算一個資源 |

## Server

### 資料

migration `add_user_nickname`（`.tx.up.sql` / `.tx.down.sql`）：

```sql
ALTER TABLE users ADD COLUMN nickname text;
UPDATE users SET nickname = left(split_part(email, '@', 1), 30);
ALTER TABLE users ALTER COLUMN nickname SET NOT NULL;
```

down：`ALTER TABLE users DROP COLUMN nickname;`

### API

全部向下相容（舊版 App 會長期存在，§3.4）：

```yaml
paths:
  /v1/auth/register:
    post:
      requestBody:
        content:
          application/json:
            schema:
              $ref: "#/components/schemas/Registration"   # 原本是 Credentials
  /v1/me:
    patch:
      operationId: updateMe
      tags: [auth]
      summary: 更新自己的個人資料
      description: 只更新有送的欄位。
      security:
        - bearerAuth: []
      requestBody:
        required: true
        content:
          application/json:
            schema:
              $ref: "#/components/schemas/UserUpdate"
      responses:
        "200":
          description: 更新後的使用者
          content:
            application/json:
              schema:
                $ref: "#/components/schemas/User"
        default:
          $ref: "#/components/responses/Problem"

components:
  schemas:
    Registration:
      type: object
      required: [email, password]
      properties:
        email:
          type: string
        password:
          type: string
          description: 8–128 個字元
        nickname:
          type: string
          description: 1–30 個字；沒送時用 email 的 @ 前面那段（截到 30 個字）
    UserUpdate:
      type: object
      properties:
        nickname:
          type: string
          description: 1–30 個字
    User:
      required: [id, email, nickname, createdAt, isDesigner]   # 加 nickname
      properties:
        nickname:
          type: string
```

- 登入繼續用 `Credentials`。
- 回傳 `User` 的地方（註冊、登入、取消刪除的 `AuthResult`、`GET /v1/me`、`PATCH /v1/me`）都帶 `nickname`。

### auth 領域

- `model.go`：`User` 加 `Nickname`；新增 `ErrInvalidNickname = apperr.New("INVALID_NICKNAME", 422, "暱稱需要 1 到 30 個字")`；`maxNicknameLength = 30`。
- `normalizeNickname(s string) (string, error)`：`textutil.Normalize` 之後要有 1 到 30 個字（rune），否則 `ErrInvalidNickname`。檢查方式和 designer 的 `displayName` 一樣。
- `defaultNickname(email string) string`：正規化後 email 的 @ 前面那段，截到 30 個 rune。和 migration 的回填用同一個規則。
- `Register(ctx, email, password, nickname string)`：`nickname` 是空字串時用 `defaultNickname`，否則 `normalizeNickname`；驗證順序：email → 密碼 → 暱稱。
- `UpdateProfile(ctx, nickname *string) (*User, error)`：取目前登入的使用者；`nickname` 為 nil 時不改、直接回傳目前的使用者；否則 `normalizeNickname`，更新 `nickname` 和 `updated_at`，回傳更新後的 `User`。

### handler

- `Register`：把 `Registration.Nickname`（沒送是 nil）轉成空字串傳給 `Register`。
- `UpdateMe`：呼叫 `UpdateProfile`，回 200 和 `User`。
- `User` 的轉換加 `nickname`。

## App

### 導覽

底部分頁列不改。其他頁面維持在根 `Stack`，新增 `settings/index`、`settings/nickname` 兩個已登入才能進的頁面。

### 「我的」頁（`app/(tabs)/me.tsx`）

照畫布 06，由上往下：

- 標題「我的」，右上角齒輪按鈕（`accessibilityLabel="設定"`），點了進 `/settings`。
- 個人資訊：圓形頭像顯示暱稱的第一個字（用 `Array.from` 取第一個字，不切開 emoji 等多個 code unit 的字）、暱稱、「加入 Morrow 第 N 天」。
- 設計師入口：沿用 `DesignerEntry` 的判斷，樣式從按鈕改成列表列：
  - 不是設計師：「申請成為設計師」；已有申請（審核中、被駁回）：「申請狀態」。
  - 是設計師（或申請已核准、`/v1/me` 還沒更新）：「我的設計師頁」「上傳作品」。
- `/v1/me` 載入中只顯示頭像和名字的位置，不顯示「載入中…」文字。

「加入 Morrow 第 N 天」：`joinedDays(createdAt, now)` 純函式放在 `features/auth/`，用手機時區的日曆日期相減再加 1，註冊當天是第 1 天。

### 設定頁（`app/settings/index.tsx`）

照 M9 的列表樣式，有返回鍵：

- 帳號：
  - 「暱稱」列，右邊顯示目前的暱稱，點了進 `/settings/nickname`。
  - 「Email」列，只顯示，不能點。
- 「登出」。
- 「刪除帳號」（紅字），點了進 `/account/delete`（M6）。
- 最下方小字顯示版本號：`Constants.expoConfig?.version`。

### 修改暱稱頁（`app/settings/nickname.tsx`）

- 一個輸入框，預填目前的暱稱，下方「儲存」按鈕。
- 送出前在 App 端檢查：去掉前後空白後要有 1 到 30 個字；不符合時顯示「暱稱需要 1 到 30 個字」，不送出。server 的 `INVALID_NICKNAME` 也顯示同樣的訊息。
- 成功時用回傳的 `User` 更新 `/v1/me` 的 query cache（`setQueryData`），然後返回設定頁。
- 送出中按鈕停用；其他錯誤顯示「儲存失敗，請稍後再試」。

### 註冊（`AuthForm`、`app/(auth)/register.tsx`）

- `AuthForm` 加 `withNickname` 選項：開啟時在 email 上方多一個暱稱欄位，提示「1 到 30 個字」，`onSubmit` 多帶 `nickname`。登入頁不開啟。
- 註冊頁開啟，暱稱必填：送出前檢查 1 到 30 個字，不符合時顯示錯誤、不送出。`INVALID_NICKNAME` 加進 `authErrorMessage`。

### 移除暫時的內容

「我的」頁上暫時的登出、刪除帳號按鈕，以及「暫時的『我的』」「暫時的入口」註解。

## 驗證

- server：`make check-gen`、`make test`；migration 測試涵蓋既有使用者的回填（email 的 @ 前面那段，超過 30 個字時截斷）。
- App：`pnpm --filter mobile lint`、`make test`（typecheck、jest）。jest 測試涵蓋：`joinedDays`（同一天、跨日、跨月）、「我的」頁的設計師入口各狀態、設定頁各列的導覽、修改暱稱的檢查和成功後更新 cache、註冊頁的暱稱必填。
- 實機：註冊時填暱稱、「我的」頁顯示正確、改暱稱後回到「我的」立刻更新、登出和刪除帳號從設定頁進得去。
