# 上傳作品的使用體驗修正 設計

日期：2026-12-18｜範圍：App 端（`apps/mobile`），不動 API｜上一輪：`2026-12-14-work-upload-design.md`

## 為什麼

使用者 2026-12-18 在 iPhone（Release）實測上傳，遇到三個問題：

1. 選完影片後畫面卡 1～2 秒才出現封面選取器。
2. 上傳完記憶體沒有釋放。
3. 輸入作品描述時，鍵盤一打開畫面就跳到最下面，正在輸入的欄位被捲走。

## 原因與做法

| 問題 | 原因 | 做法 |
|---|---|---|
| 1. 選完卡住 | `pickVideo` 用 `videoExportPreset` 讓 iOS 先轉成 H.264 1080p，轉完才回傳，期間畫面沒有變化 | 選影片的視窗一關就進入「準備中」：在封面選取器的位置顯示轉圈和「正在準備影片…」，轉完換成封面選取器；取消或失敗回到原本的畫面（失敗照舊顯示錯誤） |
| 2. 記憶體沒有釋放 | `tus-js-client` 在 React Native 用 XHR 把整個檔案讀成 Blob，它的 `FileSource.close()` 不做事，React Native 的 Blob 要 `close()` 才會釋放原生記憶體 | 傳入自訂 `fileReader`：同樣把 uri 讀成 Blob，`close()` 時呼叫 `blob.close()`；上傳成功、放棄（abort）後都會關。上傳成功後刪掉 iOS 匯出的暫存影片檔（`expo-file-system`），失敗或取消時保留給重試 |
| 3. 鍵盤把畫面捲到底 | 上傳表單用了共用的 `useKeyboardAwareScroll`，鍵盤出現就捲到底（這是為登入這類短表單設計的） | 上傳表單不用這個 hook，改用 ScrollView 的 `automaticallyAdjustKeyboardInsets`，系統只把輸入中的欄位捲到鍵盤上方；其他表單維持原樣 |

## 不做

- 不改成從磁碟邊讀邊傳（自己實作 tus 續傳）：上傳中整支影片仍在記憶體裡，只是傳完會釋放。之後檔案變大或真機記憶體不足時再評估。
- 不改其他表單的鍵盤行為。

## 方案

- **A. 釋放 Blob（採用）**：改動小，保留 tus 的續傳。
- B. 用 `expo-file-system` 的上傳從磁碟串流：記憶體最低，但沒有從中間續傳，斷線要整支重傳或自己實作 tus。

## 驗證

- 單元測試：準備中狀態、fileReader 會關閉 Blob、成功後刪暫存檔、上傳表單不再呼叫 scrollToEnd。
- 真機：選影片後馬上看到轉圈；連續上傳 3 支，Xcode Memory gauge 每次傳完會降回去；點作品描述時欄位留在鍵盤上方。
