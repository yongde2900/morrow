# 草稿（開發順序 11d）

上傳作品時可以存成草稿，之後在作品管理頁預覽、發布。兩端都要改：先 server PR，再 App PR（`feat/drafts-app`）。

畫布：上傳頁 ProUpload（「存草稿」「發布作品」兩個按鈕）、作品管理 ProWorks（「草稿」篩選、草稿標籤、草稿的操作選單有「發布作品」）。

## 範圍

| 這一輪做 | 不做 |
|---|---|
| 上傳時存草稿（影片照樣上傳、轉檔） | 只存在本機、不上傳的草稿 |
| 作品管理頁的「草稿」篩選和草稿標籤 | 已發布的作品改回草稿（畫布上沒有） |
| 設計師預覽自己的草稿（簽章網址） | 篩選鈕上的數量 |
| 發布草稿；轉檔還沒完成時，轉檔完成後自動發布 | |
| 編輯、刪除草稿 | |

## 狀態

`works.status` 新增 `draft`：設計師還沒要求發布的作品。

```
建立（draft: false） → processing ─轉檔完成─→ 審核 → published
建立（draft: true）  → draft ─發布─→ processing（已轉檔就排審核）→ published
processing / draft ─轉檔失敗或逾時─→ failed
```

- 公開規則不變：只有 `published`（且沒有自己下架、沒有被隱藏）公開。草稿永遠不公開，影片維持需要簽章。
- 審核（`Moderate`）照舊只處理 `processing`。草稿轉檔完成後只填長度和寬高，不排審核，維持 `draft`。
- 發布草稿是把它送回 `processing`，由原本的流程發布，所以審核一定在發布前執行（之後接 Rekognition 也不會被跳過），`published_at` 照舊是審核通過的時間。

## server

### migration

- `works_status_check` 加入 `'draft'`。down 時把 `draft` 的作品改成 `processing` 再還原 check（草稿在舊版程式裡會照一般作品發布）。
- `TestWorkStatusCheck` 跟著改。

### model

- `StatusDraft Status = "draft"`。
- `docs/tech-stack.md` 的 `work` 狀態一節：狀態列出 `draft`，拿掉「`draft` 在作品管理那一輪加入」。§ 本機儲存那一列的「草稿」拿掉（草稿存在 server）。§10 的 11d 標成已完成（App PR 合併時）。

### 建立

- `WorkInput` 加選填的 `draft: boolean`（預設 false）。`CreateInput.Draft` 為 true 時作品一建立就是 `draft`，否則照舊是 `processing`。

### 轉檔、失敗、對帳

等轉檔結果的條件從「`processing` 且沒有長度」改成「`processing` 或 `draft`，且沒有長度」：

- `lockAwaitingVideo`、`staleProcessing`：狀態條件改成 `IN (processing, draft)`。
- `failProcessing`：`processing` 或 `draft` 都可以改成 `failed`。
- `HandleVideoEvent`：轉檔合格時照舊填長度；作品是 `processing` 才排 `ModerateArgs`，是 `draft` 時不排。
- 註解和函式名稱裡的「處理中」跟著改成涵蓋草稿的說法（例如 `staleProcessing` 改名 `staleAwaitingVideo`）。

### 發布草稿

- `WorkUpdate` 加 `draft: boolean`，`UpdateInput.Draft`。
- `draft: false`：作品必須是 `draft`，否則回 `ErrWorkStatusConflict`。在交易裡改成 `processing`；已經有長度（轉檔完成）時在同一個交易裡排 `ModerateArgs`。沒有長度時只改狀態，轉檔完成時 `HandleVideoEvent` 看到 `processing` 就會排審核。
- `draft: true` 回 422（新的錯誤碼 `INVALID_DRAFT`，列進 `ProblemCode`）。
- `draft` 和 `unlisted`、`pinned` 同時出現回 `ErrWorkStatusConflict`。
- `unlisted`、`pinned` 維持只有 `published` 可以用，草稿回 `ErrWorkStatusConflict`。

### 編輯

- `UpdateContent` 允許 `draft`。封面時間：有長度時照舊檢查不能超過長度（`ErrCoverAfterEnd`）；還沒有長度時只做建立時的範圍檢查，轉檔完成時 `HandleVideoEvent` 原本就會把超過長度的封面時間往前調。

### 預覽

- `visibleTo`：設計師本人可以看自己 `draft` 的作品；其他人照舊只看得到公開的。
- `MediaURLs`：`draft` 和已下架一樣回簽章網址。還沒轉檔完成的草稿也回網址，但影片還不能播；App 用 `durationMs` 判斷能不能預覽。

### 篩選

- `MyWorkFilter` 加 `draft`（`status = draft`）。`listMyWorks` 的說明改成列出所有狀態。

### API 文件

- `WorkStatus` enum 加 `draft`，說明加「draft 草稿（設計師還沒發布）」。
- `createMyWork` 的說明：`draft: true` 時作品存成草稿，轉檔完成後不會自動發布。

## App

- **上傳頁**（`UploadForm`、`useUploadWork`）：底部「發布作品」旁邊加「存草稿」（畫布 ProUpload），送出時帶 `draft: true`，其他流程（建立、tus 上傳、進度、完成後回到作品分頁）相同。上傳中兩個按鈕都停用。
- **狀態**（`visibility.ts`）：`Visibility` 加 `draft`，標籤「草稿」。
- **作品管理頁**（`ManageWorkList`）：篩選鈕加「草稿」（`filter=draft`，放在「全部」「已發布」之後）。草稿標籤底色 `#F2ECEF`、字色 `#6E5763`（畫布 ProWorks），顏色放進 `ui/` 的設計 token。
- **操作選單**（`WorkActionSheet`）：草稿有「編輯作品」「發布作品」「刪除作品」，沒有下架和置頂。「發布作品」送 `PATCH { draft: false }`，成功後清單和設計師頁失效重抓。
- **預覽**：草稿有 `durationMs` 時可以點開播放頁播放（簽章網址），播放頁標示「草稿」；還沒轉檔完成的草稿點了不開，顯示「處理中」。
- **錯誤訊息**：`INVALID_DRAFT` 不需要（App 只送 false）；發布遇到 `WORK_STATUS_CONFLICT` 沿用作品操作既有的「作品狀態已經改變，請重新整理」。
- 設計師頁的作品分頁（公開清單）不受影響，草稿本來就不在公開清單裡。

## 兩端相容（這次的例外）

server PR 在 `WorkStatus` 加 `draft` 之後，App 的 `visibility.ts` 會在 typecheck 失敗（它把 `published` 以外的 `status` 直接當成 `Visibility`）。使用者決定（2026-12-30）只用 `WorkStatus` 判斷草稿，不為相容另加欄位，所以：

- server PR 的 CI（`make test` 的 App typecheck、「App」檢查）會是紅的，PR 描述寫明原因。
- App PR 緊接著開，兩個 PR 連著合併，main 只在兩次合併之間紅。
- `CLAUDE.md`「server PR 必須讓 App 繼續通過 typecheck」的規則不改，這次是例外。

## 測試

- service：存草稿建立 `draft`；草稿轉檔完成不排審核、維持 `draft`；草稿轉檔失敗和逾時變 `failed`；發布已轉檔的草稿 → `processing` 並排審核 → 審核後 `published`；發布未轉檔的草稿 → `processing`，之後轉檔事件排審核；非草稿發布回衝突；`draft: true` 回 422；草稿不能下架、置頂；草稿可以編輯（有長度、沒長度兩種）；`draft` 篩選；本人看得到草稿和簽章網址、別人 404；公開清單和動態不含草稿。
- migration：`draft` 通過 check；down 把草稿改成 `processing`。
- handler：`draft` 欄位的轉換、`INVALID_DRAFT`。
- App：存草稿送出 `draft: true`；草稿篩選和標籤；操作選單只有三個選項、發布送 `draft: false`；未轉檔草稿點了不開。
