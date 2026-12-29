# Android 待處理事項

iOS 先上架，Android 之後推出（`docs/tech-stack.md`）。開發時遇到 Android 需要另外處理、但這次先不做的地方，記在這裡；開始做 Android 版時逐項處理並在模擬器或實機上確認。上架規定（Google Play）見 `docs/tech-stack.md` §9。

## 程式

- **M8 暫時無法連線**（`features/service/components/ServiceUnavailableOverlay.tsx`）：`accessibilityViewIsModal` 只在 iOS 有效。Android 上 TalkBack 仍會讀到底下的頁面，實體返回鍵也會讓底下的 `Stack` 返回。做法：M8 顯示時在 `Stack` 外層設 `importantForAccessibility="no-hide-descendants"`，並用 `BackHandler` 攔下返回鍵。
- **表單和鍵盤**（`AuthForm`、`DeleteAccountForm`）：`KeyboardAvoidingView` 在 Android 上不設 `behavior`，靠系統調整畫面大小；還沒在 Android 上確認鍵盤不會蓋住輸入框和按鈕。`UploadForm`、`ApplicationForm`、`ContactForm` 不用 `KeyboardAvoidingView`，靠 ScrollView 的 `automaticallyAdjustKeyboardInsets`，這個屬性只在 iOS 有效；Android（edge-to-edge）上沒有東西讓輸入框和底部按鈕留在鍵盤上方，要另外處理（例如 `KeyboardAvoidingView` 或 `adjustResize`）。
- **M11 編輯服務**（`features/designer/components/ServiceSheet.tsx`）：面板是畫面內的 View，Android 的實體返回鍵會直接離開服務項目頁，TalkBack 也讀得到底下的清單。做法：面板開著時用 `BackHandler` 關閉面板，清單設 `importantForAccessibility="no-hide-descendants"`。
- **M10 拖曳排序和鍵盤**（`ServiceList`、`ServiceSheet`）：還沒在 Android 上確認。
- **字型**（`ui/theme.ts`）：Android 用字型檔名（例如 `NotoSansTC_400Regular`），名稱錯了不會報錯，只會變回系統字型；還沒在 Android 上確認。
- **選影片**（`expo-image-picker`）：Android 要用系統的 Photo Picker，並確認不需要 `READ_MEDIA_VIDEO` 權限（Google Play 對這個權限有限制）；`app.json` 的 plugin 已經關掉相機和麥克風權限，確認打包後的 `AndroidManifest.xml` 沒有多的權限。
- **影片格式**（作品上傳）：iOS 匯出 H.264 1080p，Android 相簿的影片可能是 HEVC 或 VP9、方向用旋轉旗標標示；還沒確認 server 的直式判斷、封面截圖、上傳表單的預覽和播放在 Android 上都正確。
- **分頁列**（`app/(app)/(tabs)/_layout.tsx`）：透明、`position: 'absolute'` 的分頁列，以及首頁和我的用 `useBottomTabBarHeight()` 避開它，還沒在 Android 上確認（手勢導覽列、三按鈕導覽列下高度和 safe area、影片延伸到底下的樣子）。
- **影片流**（`features/feed`）：`snapToInterval`／`disableIntervalMomentum` 一次一支的捲動手感、3 個播放器的記憶體都還沒在 Android 上確認。

## 上架

- **網頁版刪除帳號**：Google Play 要求除了 App 內，也要能在網頁上申請刪除帳號（`docs/tech-stack.md` §9）。等管理後台（`apps/web`，開發順序 #29）有網頁之後做，Android 上架前完成。

## 設定

- `app.json` 的 `android.package`：和 iOS 的 `bundleIdentifier` 一樣，等上架準備時再加。
