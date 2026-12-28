# 編輯作品：描述、標籤、服務、封面

> 日期：2026-12-28
> 狀態：設計確定

開發順序 #11c（`docs/tech-stack.md` §10，#11 拆成四輪的第三輪）。依使用者決定（2026-12-28），從 11b 的 server 分支 `feat/work-manage` 接續開 `feat/work-edit`，不等 11a、11b 合併。兩端都要改：先 server PR，再 App PR。畫面：[Morrow App 介面設計](https://claude.ai/artifact/TGh3UM5pq6hdryEefizz8E) 的「D4 作品管理」操作選單第一項「編輯作品」，連到上傳畫面（`WorkUpload`），所以編輯頁沿用上傳表單。

## 為什麼

作品上傳後，描述打錯字、標籤選錯、關聯的服務改名或下架、封面停在不好看的一格，都只能刪掉重傳，觀看數和置頂也跟著沒了。

## 範圍

| 這一輪做 | 先不做 |
|---|---|
| 編輯描述、風格標籤、關聯服務（可取消）、封面時間 | 換影片（要重傳，等同刪掉再上傳） |
| 已發布（含自己下架）和被管理員下架的作品可以編輯（使用者決定） | 處理中、失敗的作品（處理中還不知道影片長度、沒有可播的網址，選不了封面；失敗的只能刪掉重傳） |
| 作品管理頁操作選單加「編輯作品」 | 編輯紀錄、被管理員下架的作品編輯後自動送審（恢復仍由管理員 `make work-unhide`） |

## 做法的選擇

API 的形狀：

| 做法 | 取捨 |
|---|---|
| A. 擴充 11b 的 `PATCH /v1/me/works/{id}` | 取消關聯服務要分辨「沒送」和「送 null」，oapi-codegen 產生的指標分不出來；可編輯的狀態（含 hidden）和可下架、置頂的狀態（只有 published）不同，同一個請求混在一起時錯誤規則變複雜 |
| **B. 新增 `PUT /v1/me/works/{id}/content`（採用，使用者決定）** | 整份內容一起送，`serviceId` 沒送就是不關聯服務；編輯頁本來就是整個表單一起儲存；規則只寫一份 |

## Server

### work 領域（`service_manage.go`）

```go
// ContentInput 是作品的內容；ServiceID 是 nil 時不關聯服務。
type ContentInput struct {
	Description string
	Tags        []string
	ServiceID   *uuid.UUID
	CoverTimeMS int
}

// UpdateContent 更新自己作品的描述、標籤、關聯服務和封面時間。
// 只有 published（含自己下架）和 hidden 可以編輯，其他狀態回傳 ErrWorkStatusConflict；不是自己的作品回傳 ErrWorkNotFound。
// 服務不是自己的或不存在時回傳 designer.ErrServiceNotFound；封面時間不小於影片長度時回傳 ErrCoverAfterEnd。
// 不改狀態、下架、置頂、published_at，也不呼叫影片服務（封面網址只是 time 參數）。
func (s *Service) UpdateContent(ctx context.Context, designerID, workID uuid.UUID, in ContentInput) (*Detail, error)
```

- 驗證沿用上傳（`Create`）：`normalizeDescription`、`normalizeTags`、`validateCoverTime`，服務用 `designer.ServiceItemsByID` 檢查是自己的。這些在交易外先做。
- 交易裡：`lockOwnWork` 鎖自己的作品 → 檢查狀態 → `cover_time_ms < duration_ms`（published、hidden 的作品一定有 `duration_ms`）→ `ensureTags` → 更新 `description`、`tag_ids`、`service_id`、`cover_time_ms`。
- 新錯誤 `ErrCoverAfterEnd = apperr.New("INVALID_COVER_TIME", 422, "封面時間需要在影片長度以內")`：和 `ErrInvalidCoverTime` 同一個 code，App 不用分辨。
- 不再被任何作品使用的標籤留著（和上傳一致）；標籤作品數是查詢時算的，自動正確。

### API

```yaml
  /v1/me/works/{workId}/content:
    put:
      operationId: updateMyWorkContent
      tags: [work]
      summary: 編輯自己作品的描述、標籤、關聯服務和封面
      description: 已發布（含自己下架）和被管理員下架的作品可以編輯，否則回 409 WORK_STATUS_CONFLICT。
      security:
        - bearerAuth: []
      requestBody:
        required: true
        content:
          application/json:
            schema:
              $ref: "#/components/schemas/WorkContentInput"
      responses:
        "200":
          description: 更新後的作品
          content:
            application/json:
              schema:
                $ref: "#/components/schemas/Work"
        default:
          $ref: "#/components/responses/Problem"

components:
  schemas:
    WorkContentInput:
      type: object
      required: [description, tags, coverTimeMs]
      properties:
        description:
          type: string
        tags:
          type: array
          items:
            type: string
        serviceId:
          type: string
          description: 沒送就是不關聯服務
        coverTimeMs:
          type: integer
    Work:
      properties:
        coverTimeMs:        # 新增；不設必填（App 的測試 fixture 是型別化的），server 一律回傳
          type: integer
          description: 封面取影片的第幾毫秒
```

- 回應的 `Work` 照 `MediaURLs` 的規則給網址（公開的用公開網址，已下架、被管理員下架的用簽章網址）。
- 錯誤：`INVALID_DESCRIPTION`、`INVALID_TAGS`、`INVALID_TAG`、`INVALID_COVER_TIME`（422）、`SERVICE_NOT_FOUND`、`WORK_NOT_FOUND`（404）、`WORK_STATUS_CONFLICT`（409）。
- `make breaking` 要確認沒有 breaking change（新增端點和回應欄位）。

## App

### 入口

作品管理頁的操作選單（`WorkActionSheet`）第一項「編輯作品」：已發布（含已下架）和被管理員下架的作品才有。按下關閉選單，開 `/works/edit/<id>`。

### 編輯頁（`app/works/edit/[id].tsx`，和上傳頁 `app/works/new.tsx` 放在一起）

- 只負責組合：`useEditWork(id)` 取作品（本人看得到自己下架的作品，含簽章播放網址）並儲存、`useDesignerProfile(自己的 id)` 取服務清單（和上傳頁一樣）、`UploadForm`。
- 載入中、載入失敗、作品不是可編輯的狀態時用 `ScreenMessage`（「無法載入作品，請返回後再試一次」）。
- 儲存成功回到上一頁（作品管理頁）。

### 表單（沿用 `features/work/components/UploadForm`）

- 新增 `initial?: { video: { uri, durationMs }, coverTimeMs, description, tags, serviceId? }` 和 `submitLabel?`（預設「發布作品」，編輯頁傳「儲存變更」）。
- 有 `initial` 時：標題「編輯作品」、不顯示「更換影片」、影片固定是 `initial.video`（播放網址），各欄位帶入原本的值；沒有 `initial` 時和現在完全一樣。
- `CoverPicker` 新增 `initialMs?`：進度條一開始停在原本的封面（現在固定是 `defaultCoverTimeMs`）。

### 取得和儲存（`features/work/hooks/useEditWork.ts`）

- `useEditWork(id, designerId)`：用 `useWork(id)` 取作品、`editInitial(work)` 轉成表單初始值（不能編輯時是 `undefined`），儲存呼叫 `PUT /v1/me/works/{id}/content`。
- 成功：讓 `GET /v1/me/works`（所有篩選）、自己的 `GET /v1/designers/{id}/works`、這支作品的 `GET /v1/works/{id}` 失效。
- 失敗：描述、標籤、封面、服務的錯誤沿用上傳時的訊息；`WORK_STATUS_CONFLICT` →「作品狀態已經改變，請重新整理」；`WORK_NOT_FOUND` →「這支作品已經不存在」；其他沿用上傳的 `workErrorMessage`。

### 分支

從 11b 的 App 分支 `feat/work-manage-app` 開 `feat/work-edit-app`，再 merge `feat/work-edit`，PR 的 base 設成 `feat/work-edit`（#33 合併前 diff 會暫時多出前面幾輪的 App 改動）。開分支時再確認一次。

## 驗證

- server：`make check-gen`、`make breaking`、`make test`。領域測試涵蓋：published、已下架、hidden 可以編輯，processing、failed 回衝突；別人的作品 404；別人的服務、不存在的服務；封面等於或超過影片長度；標籤正規化、去重、保留順序，新標籤會建立；不送 `serviceId` 會取消關聯；狀態、`unlisted_at`、`pinned_at`、`published_at` 不變。handler 測試：`PUT` 之後 `GET /v1/works/{id}` 拿到新內容和 `coverTimeMs`。
- App：`pnpm --filter mobile lint`、`make test`。jest 涵蓋：`UploadForm` 編輯模式帶入原本的值、沒有「更換影片」、按鈕文字；`CoverPicker` 的 `initialMs`；選單依狀態有沒有「編輯作品」；hook 成功後查詢失效、錯誤訊息；整合測試：作品管理 → 編輯作品 → 改描述和標籤 → 儲存 → 清單和設計師頁更新。
- 實機：已發布、已下架、被管理員下架的作品各編輯一次，確認封面、描述、標籤、服務在設計師頁和播放頁都更新。
