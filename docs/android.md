# Android 待處理事項

iOS 先上架，Android 之後推出（`docs/tech-stack.md`）。開發時遇到 Android 需要另外處理、但這次先不做的地方，記在這裡；開始做 Android 版時逐項處理並在模擬器或實機上確認。上架規定（Google Play）見 `docs/tech-stack.md` §9。

## 程式

- **M8 暫時無法連線**（`features/service/components/ServiceUnavailableOverlay.tsx`）：`accessibilityViewIsModal` 只在 iOS 有效。Android 上 TalkBack 仍會讀到底下的頁面，實體返回鍵也會讓底下的 `Stack` 返回。做法：M8 顯示時在 `Stack` 外層設 `importantForAccessibility="no-hide-descendants"`，並用 `BackHandler` 攔下返回鍵。
- **表單和鍵盤**（`AuthForm`、`ApplicationForm`、`DeleteAccountForm`）：`KeyboardAvoidingView` 在 Android 上不設 `behavior`，靠系統調整畫面大小；還沒在 Android 上確認鍵盤不會蓋住輸入框和按鈕。
- **字型**（`ui/theme.ts`）：Android 用字型檔名（例如 `NotoSansTC_400Regular`），名稱錯了不會報錯，只會變回系統字型；還沒在 Android 上確認。

## 設定

- `app.json` 的 `android.package`：和 iOS 的 `bundleIdentifier` 一樣，等上架準備時再加。
