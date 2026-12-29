# 領域切分與跨領域處理

新增領域、或一個功能牽涉多個領域時，用這份文件判斷怎麼切、怎麼接。規則本身（領域清單、依賴方向、import 表）以 `CLAUDE.md` 的「後端分層」一節為準；這裡說明那些規則背後的判斷方式。

## 為什麼按領域切，而不是按 controller / service / repo 切

按層切時，一個功能的程式散在三個 package，改一個功能要動三個地方，而且同一層裡的程式彼此無關。按領域切時，一起改的程式放在一起（Parnas 的資訊隱藏、高內聚），而且 Go 的 package 可見性會替我們守住邊界：

- `store` 是小寫，其他領域拿不到，只能呼叫對方公開的 `Service`。
- Go 不允許 import 循環，依賴方向畫錯時編譯不過。

所以這個專案是「外層按領域、內層按層」：每個領域裡仍有 `service.go`、`store.go`、`model.go`；`handler` 集中在一個 package，負責 API 型別轉換。

## 一、怎麼切領域

### 1. 從業務的名詞和規則開始，不從資料表開始

先列出核心名詞（使用者、設計師、店家、作品、留言、檢舉），再問每個名詞**有哪些規則必須隨時成立**：

- 作品的狀態只能照規定的方向轉換。
- 一個使用者同時只能有一筆審核中的設計師申請。
- 服務項目的排序必須連續。

一條規則牽涉到的資料，放在同一個領域，由同一個交易保證。

### 2. 用這幾個問題檢查邊界

| 問題 | 答案指向 |
|---|---|
| 這兩份資料**總是一起改**嗎？ | 是 → 同一個領域 |
| 有沒有一條規則**同時牽涉**這兩份資料？ | 有 → 同一個領域，在同一個交易裡保證 |
| 是不是**同一個詞、不同意思**？ | 是 → 分開。「使用者」在 `auth` 是帳號和登入，在 `designer` 是對外的專業檔案 |
| 刪掉 A 之後，B 還有意義嗎？ | 沒有 → B 屬於 A。服務項目屬於設計師 |
| 兩塊會不會**以不同速度、因為不同理由**改變？ | 會 → 分開。登入方式和作品上傳的變動互不相關 |
| 由誰負責？ | 不同角色負責的傾向分開。審核是管理員的事，作品是設計師的事 |

### 3. 決定依賴方向

畫出「誰需要誰」，讓箭頭只朝一個方向：

- 越基礎、越多人用的放下面（`auth`、`moderation`）。
- 越接近具體產品功能的放上面（`work`、`social`）。
- **被依賴的一方不知道上面有誰**。`auth` 不知道 `designer` 存在；`moderation` 只存其他領域的 ID。

### 4. 寧可一開始切粗，之後再拆

切太細時，跨領域的呼叫和交易會變多，比切太粗更痛。等一個領域變大、內部出現兩群互不相關的程式時再拆，例如之後 `social` 的留言長大了，再拆成自己的領域。「開發該功能時才建立領域」這條規則就是在避免太早切細。

## 二、跨領域怎麼處理

由輕到重有六種做法。能用輕的就不用重的。

### 1. 需要對方的資料：呼叫對方公開的 Service

```go
// domain/work/service.go
d, err := s.designer.ActiveDesigner(ctx, designerID)
```

- 只透過對方的 `Service`，不用對方的 store，也不直接查對方的表。
- 呼叫方向必須符合依賴方向圖。

### 2. 只需要知道對方是誰：存 ID

作品存 `designer_id`；`moderation` 只存 `target_id`，不設外鍵。需要對方的詳細資料時再走做法 1。跨領域的外鍵不寫 `ON DELETE`，刪除由 flow 依依賴方向從上往下處理（見 `CLAUDE.md`「資料庫」）。

### 3. 下層要在某個時間點讓上層做事：由上層傳函式下去

`auth` 申請刪除帳號時要隱藏設計師資料和作品，但 `auth` 不能 import 它們。所以 `auth` 收一個函式，由上層的 `account` 提供：

```go
// domain/auth/service_deletion.go
func (s *Service) RequestDeletion(ctx context.Context, password string,
	hide func(ctx context.Context, tx bun.Tx, userID uuid.UUID) error) (time.Time, error)

// flow/account/account.go
return s.auth.RequestDeletion(ctx, password, s.hideUser) // hideUser 呼叫 designer、work
```

`auth` 只知道「在這個時間點、在這個交易裡呼叫這個函式」，不知道函式做了什麼。下層定義型別，上層提供實作，這就是依賴反轉。

### 4. 要協調好幾個領域：放進 flow

一個操作要依序動好幾個領域、又不屬於其中任何一個時，建立 `flow/<主題>`：

- `account`：帳號刪除，動 `auth`、`designer`、`work`。
- `enforcement`：管理員下架作品，動 `work` 和 `moderation`；影片服務由 `work` 在同一個交易裡排工作對齊。

依賴方向不允許時也用 flow：A 需要呼叫 B 但圖上不允許，就把這段邏輯移到 flow，由 flow 分別呼叫 A 和 B。flow 可以 import 任何領域；領域不 import flow；flow 之間不互相 import。

### 5. 必須一起成功或一起失敗：同一個交易，明確傳 tx

```go
// flow/enforcement/enforcement.go
err := s.db.RunInTx(ctx, func(ctx context.Context, tx bun.Tx) error {
	if err := s.work.Hide(ctx, tx, workID, reason); err != nil {
		return err
	}
	return s.moderation.Record(ctx, tx, moderation.TargetWork, workID, moderation.ActionHide, &reason)
})
```

- 誰決定交易邊界，誰呼叫 `RunInTx`：通常是 flow，或只動自己的領域 service。
- 被呼叫的一方提供收 `tx bun.Tx` 的公開方法，自己不開交易，在裡面用 `s.store.withTx(tx)`。
- 只用在**真的必須同時成立**的情況：下架作品和審核紀錄、帳號狀態和隱藏。能延後的不要塞進同一個交易，交易越大鎖越久。
- 交易裡不呼叫外部服務：需要外部服務的結果才能寫入時，先在交易外呼叫（例如 `work.Create` 先向影片服務取得上傳網址）；寫入之後才要通知外部時交給做法 6。

### 6. 可以晚一點完成：在交易裡排 River 工作

```go
// domain/work/service_account.go
s.inserter.InsertTx(ctx, tx, DeleteVideoArgs{VideoID: videoID}, nil)
```

- 適合呼叫外部服務，以及可以延遲的同步：刪除影片、審核影片、通知、統計數字。
- 工作跟著交易 commit 或 rollback，不會出現「資料改了、工作沒排到」或反過來的情況（transactional outbox）。
- worker 失敗會重試，所以必須能安全地重複執行。

### 怎麼選

```
需要對方的資料？                         → 1. 呼叫對方的 Service（加上 2. 存 ID）
下層要在某個時間點讓上層做事？           → 3. 由上層傳函式下去
要協調多個領域，或依賴方向不允許？       → 4. 放進 flow
多個領域的變更必須同時成立？             → 5. 同一個交易，傳 tx
可以晚幾秒，或要呼叫外部服務？           → 6. 交易裡排 River 工作
```

三個問題通常就能決定：**一定要原子嗎？會不會讓依賴反向？是讀還是寫？**

## 三、還沒決定的地方

### 跨領域讀取（feed）

首頁推薦要同時讀作品、設計師、店家、按讚數、封鎖名單，並依熱度、距離、風格偏好排序。逐一呼叫五個 Service 太慢，也無法在資料庫裡排序和分頁。開始做 feed 之前要在兩者之間選一個，並寫進 `CLAUDE.md`：

- **讀取模型**：建一張專給推薦用的表，各領域寫入時（或透過 River 工作）更新它，查詢只讀這張表。邊界乾淨，代價是資料會晚一點一致，而且要處理重建。
- **明確的例外**：允許一個專門負責查詢的 package 直接 JOIN 多個領域的表，只能讀、不能寫。簡單，代價是表結構變動時要一起改這個 package。

### 其他要在相關功能開始前決定的

- **風格偏好放哪裡**：標籤在 `work`，但使用者的偏好如果放在 `auth`，`auth` 不能 import `work`，只能存標籤 ID。
- **位置和距離**：店家地址在 `shop`，作品的距離是透過設計師所屬的店家算出來的；要決定距離由誰算、查詢怎麼取得座標。
- **`social` 的大小**：按讚、收藏、追蹤、留言都放在 `social`，留言（含檢舉、隱藏）長大時要考慮拆出去。
