# 服務暫時無法使用時的畫面（M8）

> 日期：2026-12-12
> 狀態：設計確定

只改 App。畫面：[Morrow App 介面設計](https://claude.ai/artifact/TGh3UM5pq6hdryEefizz8E) 的「M8 暫時無法連線」。

## 為什麼

API 連不上時，App 現在沒有任何提示：首頁一片空白，表單送出後只顯示「發生錯誤，請稍後再試」，使用者不知道是服務出問題，也不知道什麼時候可以再試。要讓使用者知道服務暫時無法使用，並在恢復後自動回到原本的畫面。

## 目標與不做的事

- 目標：任何畫面的請求遇到服務無法使用時，整個 App 蓋上 M8；每秒檢查一次，恢復後自動拿掉，使用者回到原本的畫面，輸入的內容保留，資料重新載入。
- 不做：
  - 不分辨「手機沒網路」和「server 掛掉」（要加 NetInfo；對使用者來說能做的事一樣，就是等）。
  - 不自動重送失敗的表單（刪除帳號這類操作不能重複執行）；恢復後使用者再按一次。
  - server 回 500 不算服務無法使用：500 是程式錯誤，維持現有的錯誤訊息，也不每秒重試。
  - 不改 server，不新增 API。

## 做法的選擇

| 做法 | 取捨 |
|---|---|
| **A. 整個 App 蓋上（使用者選的）** | 只做一個地方，之後新增的畫面自動涵蓋；畫面不卸載，輸入保留。 |
| B. 只在載入資料的畫面原地顯示錯誤 | 範圍小，但每個畫面各自處理，表單另外處理。 |

偵測放在哪裡（我的決定）：

| 做法 | 取捨 |
|---|---|
| **由 `fetcher` 判斷並回報（採用）** | 所有 API 呼叫都經過它；看得到「連不上」「逾時」和狀態碼的差別。 |
| TanStack Query 全域 `onError` | 看不到連不上和逾時的差別；不經過 Query 的呼叫會漏掉。 |

## 設計

### 什麼算「服務無法使用」（`api/fetcher.ts`）

- `fetch` 丟出錯誤（連不上）。
- 請求超過 **10 秒**沒有回應（`fetcher` 自己加的逾時）。呼叫端自己取消的請求（例如 TanStack Query 取消查詢）不算。
- 狀態碼 **502、503、504**（proxy 擋下，回應可能不是 JSON）。

這幾種情況下，`fetcher` 呼叫 `onServiceUnavailable()`，並丟出新的 `ServiceUnavailableError`（`api/` 匯出，繼承 `Error`），讓畫面可以和一般錯誤分開。其他行為（`ApiError`、401 時登出）不變。

`configureFetcher` 目前一次換掉整組 hooks；現在有兩個 feature 要註冊（auth 的 `getToken`／`onUnauthorized`，service 的 `onServiceUnavailable`），改成只覆蓋傳入的欄位，沒傳的保留原值（我的決定）。

### `features/service/`

新增的 feature，負責「服務是否可用」，不屬於現有的任何領域。`CLAUDE.md`「App 分層」的 feature 清單加上 `service`。

- `store.ts`：Zustand，`status: 'available' | 'unavailable'`，`markUnavailable()`、`markAvailable()`。不持久化。
- 註冊：在 App 啟動時呼叫 `configureFetcher({ onServiceUnavailable: markUnavailable })`，做法和 auth 的 `initAuth()` 一樣。
- 重新連線（`unavailable` 時才執行）：
  - 打 `GET /v1/app/config`（不用登入），每次最多等 **3 秒**。
  - 上一次結束後等 **1 秒**再打下一次，不會同時有兩個檢查。
  - 成功（2xx）→ `markAvailable()`，接著讓所有查詢失效並重新載入目前畫面用到的查詢（`queryClient.invalidateQueries()`）。
  - App 在背景時暫停；回到前景時馬上檢查一次。
- `components/ServiceUnavailableScreen.tsx`：M8 畫面，文案照畫布：
  - 標題「暫時無法連線到 Morrow」
  - 說明「請確認網路連線，或稍後再試。連線恢復後，會自動回到剛才的畫面。」
  - 白色卡片內有轉圈圖示和「正在重新連線…」
  - 沒有按鈕。

### 蓋在整個 App 上（`app/_layout.tsx`）

- 根 layout 在 `Stack` 之後疊一層全螢幕的 M8（絕對定位蓋滿），`status === 'unavailable'` 時顯示。`Stack` 不卸載，所以頁面狀態和輸入的內容都保留。
- 在 auth 還在讀取 token（`status === 'loading'`，目前回傳 `null`）時也要能蓋上。
- 蓋上時收起鍵盤，並讓讀螢幕軟體只讀 M8（iOS `accessibilityViewIsModal`），底下的頁面不能點。

### 表單的錯誤訊息

送出途中服務無法使用時，恢復後表單會留著這次的錯誤。`ServiceUnavailableError` 在各 feature 的錯誤對應（例如 `features/auth/errors.ts`）顯示「連線中斷，請再試一次」，不顯示「發生錯誤，請稍後再試」。

## 驗證

- 單元測試：`fetcher` 對連不上、逾時、502/503/504、500、呼叫端取消的分類；重新連線的間隔、單次逾時、背景暫停和回到前景（fake timers）。
- 整合測試（真的路由）：首頁的請求連不上 → 出現 M8 → API 恢復 → M8 消失、首頁資料出現；表單輸入一半時 M8 出現又消失，輸入仍在。
- 模擬器：本機 API 停掉 → 拍 M8 → API 重新啟動 → 自動回到原畫面。

## 留給實作者

- 逾時和呼叫端取消如何組合（例如 `AbortController` 加上監聽呼叫端的 `signal`），只要符合上面的分類。
- 轉圈圖示用 `ActivityIndicator` 或自己畫，只要外觀接近畫布。
