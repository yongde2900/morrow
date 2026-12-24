# 作品管理頁：自己下架、重新上架、刪除、置頂

> 日期：2026-12-24
> 狀態：設計確定

開發順序 #11b（`docs/tech-stack.md` §10，#11 拆成四輪的第二輪）。依使用者決定（2026-12-24），從 11a 的 server 分支 `feat/signed-urls` 接續開 `feat/work-manage`，不等 11a 合併。兩端都要改：先 server PR，再 App PR。畫面：[Morrow App 介面設計](https://claude.ai/artifact/TGh3UM5pq6hdryEefizz8E) 的「D4 設計師端：作品管理」（刪減後）。

## 為什麼

設計師上傳作品之後就沒辦法管理：不能把作品暫時收起來、不能刪掉、也不能把代表作放在最前面。這一輪做 D4 的作品管理頁和其中的操作。

## 範圍

| 這一輪做 | 先不做（等哪一輪） |
|---|---|
| 作品管理頁：清單、篩選（全部、已發布、已下架、被管理員下架）、分頁 | 篩選鈕上的數量（要另外的計數 API）；草稿篩選（11d） |
| 設計師自己下架、重新上架（和管理員下架分開） | 編輯作品（11c） |
| 刪除作品（任何狀態，包含被管理員下架的） | — |
| 置頂（不限數量），設計師頁和作品管理頁置頂的排最前面 | — |
| 設計師頁作品格和播放頁分辨「已下架」「被管理員下架」，置頂標記 | — |

入口：自己的設計師頁作品分頁，「上傳作品」旁邊的「管理作品」（使用者決定）。畫布上 D4 是設計師端分頁列的「作品」，設計師端分頁列不在 MVP。

## 做法的選擇

設計師自己下架怎麼存：

| 做法 | 取捨 |
|---|---|
| A. 新狀態 `unpublished` | `WorkStatus` 多一個值：舊版 App 不認識、oasdiff 視為 breaking；管理員下架一支設計師已下架的作品後，恢復時回不到設計師原本的選擇 |
| **B. 另一個欄位 `unlisted_at`（採用）** | 和 `owner_hidden_at` 一樣與 `status` 互不影響；管理員下架和恢復不用改；API 只加布林欄位，向下相容 |

## Server

### 資料

migration `add_works_unlisted_pinned`（`.tx.up.sql` / `.tx.down.sql`）：

```sql
ALTER TABLE works ADD COLUMN unlisted_at timestamptz;
ALTER TABLE works ADD COLUMN pinned_at timestamptz;
-- 設計師頁和作品管理頁先取置頂的作品。
CREATE INDEX works_pinned ON works (designer_id, pinned_at DESC) WHERE pinned_at IS NOT NULL;
```

down：`DROP INDEX works_pinned; ALTER TABLE works DROP COLUMN pinned_at; ALTER TABLE works DROP COLUMN unlisted_at;`

- **公開**的定義：`status = 'published' AND unlisted_at IS NULL AND owner_hidden_at IS NULL`。影片流、設計師頁的已發布清單、`GET /v1/works/{id}` 給別人看的部分、標籤的作品數都用這個條件（`store.go` 目前寫 `owner_hidden_at IS NULL` 的三處都加 `unlisted_at IS NULL`）。`works_feed` 部分索引的 `WHERE` 也要加 `unlisted_at IS NULL`（同一個 migration 重建）。
- 只有 `published` 能設定 `unlisted_at`、`pinned_at`；自己下架時清掉 `pinned_at`。
- 管理員下架（`work.Hide`）時一併清掉 `pinned_at`，所以 `hidden` 的作品不會有 `pinned_at`。`unlisted_at` 不動：管理員恢復（`Unhide`）之後，作品維持設計師原本的選擇（原本自己下架的，恢復後仍是已下架）。

### work 領域

```go
// UpdateInput 是設計師對自己作品的操作；欄位是 nil 時不改。
type UpdateInput struct {
	Unlisted *bool
	Pinned   *bool
}

// Update 更新自己的作品。只有 published 可以操作，其他狀態回傳 ErrWorkStatusConflict；
// 不是自己的作品回傳 ErrWorkNotFound。Unlisted=true 時同時取消置頂；
// 同時傳 Unlisted=true、Pinned=true 回傳 ErrWorkStatusConflict。
// 公開狀態改變時在同一個交易裡排 SyncVisibilityArgs，commit 之後由 worker 對齊影片服務。
func (s *Service) Update(ctx context.Context, designerID, workID uuid.UUID, in UpdateInput) (*Detail, error)

// Delete 刪除自己的作品（任何狀態），在同一個交易裡排 DeleteVideoArgs 刪影片。
// 不是自己的作品回傳 ErrWorkNotFound。moderation 的紀錄不動。
func (s *Service) Delete(ctx context.Context, designerID, workID uuid.UUID) error
```

- 新的 River 工作 `SyncVisibilityArgs{WorkID}`（`work_sync_visibility`），worker 呼叫既有的 `SyncVisibility`；作品已經不存在時當作完成。
- `SyncVisibility`：公開（上面的定義，不含 `owner_hidden_at`——帳號刪除中由刪帳號流程處理）時 `SetPublic(true)`，否則 `false`。
- `CancelUpload` 換成 `Delete`（handler 改呼叫 `Delete`；`ErrWorkNotCancellable` 不再使用，移除）。刪除的影片改成排 River 工作（原本是交易後直接呼叫、失敗只記 log）。
- `Get(workID, viewerID)`：別人只看得到公開的作品；設計師本人看得到自己已發布（含已下架）和被管理員下架的作品。
- `MediaURLs`：公開的作品用公開網址；`published` 但已下架、或 `hidden` 的用簽章網址；其他狀態沒有網址。
- 清單：
  - `ListMine(designerID, filter, cursor)`：`filter` 是 `""`（全部）、`published`（公開的）、`unlisted`（已發布、已下架）、`hidden`（被管理員下架）。
  - `ListPublished(designerID, cursor)`：公開的作品。
  - 排序：第一頁（cursor 空字串）先放符合條件的全部置頂作品（`pinned_at DESC`），再接最多 30 支沒置頂的（兩者都依 `created_at DESC, id DESC`，和現在一樣）；之後的頁只有沒置頂的，游標和現在一樣。`hidden`、處理中、失敗的作品不會有 `pinned_at`。

### API

```yaml
  /v1/me/works:
    get:
      parameters:
        - $ref: "#/components/parameters/CursorParameter"
        - name: filter                      # 新增
          in: query
          required: false
          schema:
            $ref: "#/components/schemas/MyWorkFilter"
  /v1/me/works/{workId}:
    patch:                                  # 新增
      operationId: updateMyWork
      tags: [work]
      summary: 下架、重新上架、置頂自己的作品
      description: 只有已發布的作品可以操作，否則回 409 WORK_STATUS_CONFLICT；下架時同時取消置頂。
      security:
        - bearerAuth: []
      requestBody:
        required: true
        content:
          application/json:
            schema:
              $ref: "#/components/schemas/WorkUpdate"
      responses:
        "200":
          description: 更新後的作品
          content:
            application/json:
              schema:
                $ref: "#/components/schemas/Work"
        default:
          $ref: "#/components/responses/Problem"
    delete:
      summary: 刪除自己的作品              # 原本是「取消上傳」，改成任何狀態都能刪
      description: 影片會在背景刪除。

components:
  schemas:
    MyWorkFilter:
      type: string
      enum: [published, unlisted, hidden]
      description: published 是顧客看得到的；unlisted 是自己下架的；hidden 是被管理員下架的
    WorkUpdate:
      type: object
      properties:
        unlisted:
          type: boolean
        pinned:
          type: boolean
    Work:
      # unlisted、pinned 不設必填（App 的測試 fixture 是型別化的，設必填會讓 server PR 破壞 App typecheck），server 一律回傳；App 用 work.unlisted === true / work.pinned === true 判斷
      properties:
        unlisted:
          type: boolean
          description: 設計師自己下架；只有已發布的作品可能是 true，顧客看不到
        pinned:
          type: boolean
          description: 置頂；只有已發布的作品可能是 true
```

- `DELETE /v1/me/works/{workId}` 的回應不變（204）；舊版 App 只對處理中的作品呼叫，行為不變。
- `make breaking` 要確認沒有 breaking change（新增參數、端點、回應欄位都是向下相容）。

### 刪除帳號

`DeleteUserData` 不用改（作品整批刪除）。

## App

### 入口

自己的設計師頁作品分頁（`WorkGrid` 的 `isOwner`），「上傳作品」旁邊加「管理作品」，開 `/designer/works`。

### 作品管理頁（`app/designer/works.tsx`，元件在 `features/work/components/`）

- 標題「作品管理」，右上角「上傳」（開 `/works/new`），有返回鍵。
- 篩選鈕：全部、已發布、已下架、被管理員下架（`filter` 對應 `""`、`published`、`unlisted`、`hidden`），不顯示數量；選中的鈕是深色底白字（畫布 D4）。
- 每一列：封面縮圖（不公開的半透明 0.45；處理中、失敗沒有封面）、描述（沒有時是「作品」）、「關聯服務：<服務名稱>」（沒有服務時不顯示這行）、標籤（`#名稱` 以空白分隔）、置頂時有「置頂」標記、右邊的狀態標籤（已發布、已下架、被管理員下架、處理中、處理失敗）和「更多操作：<描述>」按鈕。
- 往下捲到底時載入下一頁（`nextCursor`）。
- 空的時候：「這裡還沒有作品」和「上傳第一支作品」（只有「全部」篩選時顯示按鈕；其他篩選只顯示「沒有符合的作品」）。

### 操作選單（底部 sheet）

- 標題是描述，下一行「<狀態> · 關聯服務：<服務名稱>」（沒有服務時只有狀態）。
- 公開的作品：「置頂到個人頁最前面」／「取消置頂」、「下架（顧客暫時看不到）」。
- 已下架：「重新上架」。
- 被管理員下架：顯示「下架原因：<原因>」，沒有上架的選項。
- 所有狀態：「刪除作品」（紅字）→ 確認框「刪除這支作品？」「刪除後無法復原，影片也會一起刪除。」按鈕「取消」「刪除」。
- 成功後關閉選單，讓 `GET /v1/me/works`（所有篩選）和自己的 `GET /v1/designers/{id}/works` 的快取失效。
- 失敗時在選單裡顯示：`WORK_STATUS_CONFLICT` →「作品狀態已經改變，請重新整理」；`WORK_NOT_FOUND` →「這支作品已經不存在」；其他 →「操作失敗，請稍後再試」。

### 設計師頁作品格（`WorkGrid`）

- 置頂的作品左上角有「置頂」標記（自己和別人看都有）。
- 自己的頁面：已下架的卡片標「已下架」；被管理員下架的改標「被管理員下架」和原因。兩種都顯示半透明封面、都可以點（開 `/works/{id}`），無障礙名稱是「已下架：<描述>」或「被管理員下架：<描述>」。
- 已發布、沒下架的才進影片流（`app/designers/[id]/index.tsx` 的判斷改成看 `status === 'published' && !unlisted`）。

### 播放頁（`WorkPlayer`）

- 已下架：「已下架，顧客看不到這支作品」。
- 被管理員下架：「被管理員下架，顧客看不到這支作品」和原因。

### 分支

App 部分需要 11a 的 App 改動（PR #31）和這一輪 server 的 `make gen`。開 App 分支時如果 #30、#31 還沒合併：從 `feat/signed-urls-app` 開 `feat/work-manage-app`，再 merge `feat/work-manage`，PR 的 base 設成 `feat/work-manage`（#31 合併前 diff 會暫時多出 #31 的改動）。開分支時再確認一次。

## 驗證

- server：`make check-gen`、`make breaking`、`make test`。測試涵蓋：migration（欄位、`works_pinned` 索引、`works_feed` 的條件）；`Update` 各狀態（只有 published 能操作、下架取消置頂、同時下架又置頂是衝突、別人的作品 404）並在交易裡排 `SyncVisibilityArgs`；`Delete` 各狀態（含 hidden）並排 `DeleteVideoArgs`、moderation 紀錄還在；已下架的作品不出現在影片流、設計師頁、標籤計數，別人 `GET /v1/works/{id}` 是 404，本人拿得到簽章網址；`SyncVisibility` 對已下架的作品設為不公開；清單的置頂排序和分頁（置頂只在第一頁、後面的頁不重複）、`filter`；handler 的 `PATCH`、`DELETE`、`filter`。
- App：`pnpm --filter mobile lint`、`make test`。jest 涵蓋：作品管理頁的篩選、各狀態列、選單依狀態的選項、刪除確認、成功後快取失效、錯誤訊息；`WorkGrid` 的置頂標記和兩種下架；`WorkPlayer` 兩種提示；整合測試：置頂後排到設計師頁最前面、下架後別人看不到。
- 實機：下架、重新上架、置頂、刪除各做一次，確認影片的公開狀態（另一個帳號播不播得到）跟著改。
