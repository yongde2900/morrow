# 上傳作品的使用體驗修正 設計

日期：2026-12-18｜範圍：App 端（`apps/mobile`），不動 API｜上一輪：`2026-12-14-work-upload-design.md`

## 為什麼

使用者 2026-12-18 在 iPhone（Release）實測上傳，遇到三個問題：

1. 選完影片後畫面卡 1～2 秒才出現封面選取器。
2. 上傳完記憶體沒有釋放。
3. 輸入作品描述時，鍵盤一打開畫面就跳到最下面，正在輸入的欄位被捲走。
4. （使用者 2026-12-18 追加）上傳頁在「沒有影片」和「有影片」之間會整頁切換。

## 原因與做法

| 問題 | 原因 | 做法 |
|---|---|---|
| 1. 選完卡住 | `pickVideo` 用 `videoExportPreset` 讓 iOS 先轉成 H.264 1080p，轉完才回傳，期間畫面沒有變化 | 選影片的視窗一關就進入「準備中」（實作上從打開選影片視窗時就開始，因為沒有「視窗關閉」事件可用，除非改 `pickVideo`；視窗還開著時，後面就看得到轉圈）：在封面選取器的位置顯示轉圈和「正在準備影片…」，轉完換成封面選取器；取消或失敗回到原本的畫面（失敗照舊顯示錯誤） |
| 2. 記憶體沒有釋放 | `tus-js-client` 在 React Native 用 XHR 把整個檔案讀成 Blob，它的 `FileSource.close()` 不做事，React Native 的 Blob 要 `close()` 才會釋放原生記憶體 | 傳入自訂 `fileReader`：同樣把 uri 讀成 Blob，`close()` 時呼叫 `blob.close()`；上傳成功、放棄（abort）後都會關。上傳成功後刪掉 iOS 匯出的暫存影片檔（`expo-file-system`），失敗或取消時保留給重試 |
| 3. 鍵盤把畫面捲到底 | 上傳表單用了共用的 `useKeyboardAwareScroll`，鍵盤出現就捲到底（這是為登入這類短表單設計的） | 上傳表單不用這個 hook，改用 ScrollView 的 `automaticallyAdjustKeyboardInsets`，系統只把輸入中的欄位捲到鍵盤上方；其他表單維持原樣 |

## 問題 4：只有一種版面

使用者 2026-12-18 要求上傳頁不再在「沒有影片」和「有影片」兩種頁面之間切換，一律顯示有影片的版面：描述、標籤、服務和「發布作品」。

- 封面選取器的位置，沒有影片時放一個可點的空格：尺寸和位置同封面預覽（寬 180、9:16、圓角 16、置中），虛線框，中間是 `plus` 圖示、「新增影片」，下方「120 秒以內的直式影片」。整個空格是按鈕（無障礙名稱「新增影片」），送出或準備中不能按。
- 沒有影片時準備中：轉圈放在空格裡，取代空格的內容；有影片時的準備中維持原樣（隱藏選取器、顯示準備中）。
- 「更換影片」只在有影片時顯示在右上角。拿掉原本的提示文字和「選擇影片」按鈕。
- 底部列和「發布作品」一律顯示，欄位在選影片前就能編輯。沒有影片時按發布不送出，在同一行錯誤顯示「請先選擇影片」（優先於標籤的錯誤），選了影片就清掉。

## 問題 5：設計師申請表和聯繫方式表單也被捲到最下面

使用者 2026-12-18 在實機發現：設計師申請表點任何欄位，畫面都跳到最下面，正在輸入的欄位被捲走。原因和問題 3 相同：`ApplicationForm` 和 `ContactForm` 是長表單，卻用了為短表單設計的 `useKeyboardAwareScroll`，`keyboardDidShow` 時 `scrollToEnd`。

做法同問題 3：兩個表單不用這個 hook、拿掉 `KeyboardAvoidingView`，ScrollView 加 `automaticallyAdjustKeyboardInsets` 和 `keyboardDismissMode="interactive"`，底部留白 `insets.bottom + 32`，「下一欄」的 return 鍵照舊。`AuthForm`、`DeleteAccountForm` 是短表單，維持原樣，hook 不動。

## 不做

- 不改成從磁碟邊讀邊傳（自己實作 tus 續傳）：上傳中整支影片仍在記憶體裡，只是傳完會釋放。之後檔案變大或真機記憶體不足時再評估。
- 不改 `AuthForm`、`DeleteAccountForm` 的鍵盤行為，也不改 `useKeyboardAwareScroll`。

## 方案

- **A. 釋放 Blob（採用）**：改動小，保留 tus 的續傳。
- B. 用 `expo-file-system` 的上傳從磁碟串流：記憶體最低，但沒有從中間續傳，斷線要整支重傳或自己實作 tus。

## 驗證

- 單元測試：準備中狀態、fileReader 會關閉 Blob、成功後刪暫存檔、上傳表單不再呼叫 scrollToEnd。
- 真機：選影片後馬上看到轉圈；連續上傳 3 支，Xcode Memory gauge 每次傳完會降回去；點作品描述時欄位留在鍵盤上方。
