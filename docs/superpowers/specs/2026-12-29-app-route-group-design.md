# 登入後的頁面收進 (app) 群組

> 日期：2026-12-29
> 狀態：設計確定

第一次定期審查（2026-12-29）架構審查的第 3 項。只改 App。

## 為什麼

`apps/mobile/src/app/_layout.tsx` 的 `Stack.Protected guard={status === 'signedIn'}` 逐一列了 15 個受保護的畫面。Expo Router 預設所有路由都開放，`Stack.Protected` 只對列出來的畫面生效；新頁面忘了加進清單，登出狀態下就開得到，而且沒有任何警告。

## 設計

### 檔案位置

登入後才能看的頁面移到 `src/app/(app)/`（用 `git mv`，內容不改）：

```text
src/app/
├── _layout.tsx          # 根 layout：只守 (app) 和 (auth)
├── (app)/
│   ├── _layout.tsx      # 新增
│   ├── (tabs)/          # 原本的 (tabs)
│   ├── account/
│   ├── designer/
│   ├── designers/
│   ├── settings/
│   └── works/
└── (auth)/              # 不變
```

群組名稱不會出現在網址裡，所以 URL、`router.push`／`href` 的路徑、測試的 `initialUrl` 都不變。

### `(app)/_layout.tsx`

```tsx
import { Stack } from 'expo-router';

// 登入後才能看的頁面；根 layout 只在登入時開放這個群組。
export default function AppLayout() {
  return (
    <Stack screenOptions={{ headerShown: false }}>
      {/* 排在最前面：登入後和沒有指定頁面時先開首頁。 */}
      <Stack.Screen name="(tabs)" />
      {/* iOS 26 的整頁滑動返回會搶走封面進度條往右的拖曳；左緣滑動返回仍然可用。 */}
      <Stack.Screen name="works/new" options={{ fullScreenGestureEnabled: false }} />
      <Stack.Screen name="works/edit/[id]" options={{ fullScreenGestureEnabled: false }} />
    </Stack>
  );
}
```

### 根 `_layout.tsx`

`Stack.Protected` 只剩兩個群組：

```tsx
<Stack screenOptions={{ headerShown: false }}>
  <Stack.Protected guard={status === 'signedIn'}>
    <Stack.Screen name="(app)" />
  </Stack.Protected>
  <Stack.Protected guard={status === 'signedOut'}>
    <Stack.Screen name="(auth)" />
  </Stack.Protected>
</Stack>
```

其他部分（`initAuth`、`hydrate`、loading 時回 `null`、`ServiceUnavailableOverlay`、`GestureHandlerRootView`）不變。

### 取捨

登入後的頁面多一層巢狀 Stack；header 本來就隱藏，換頁和返回手勢的行為不變。

### 文件

`CLAUDE.md`「App 分層」的 `app/` 一項補上：登入後才能看的頁面放 `app/(app)/`，登出狀態的頁面放 `app/(auth)/`；根 layout 只守這兩個群組，新頁面放對資料夾就受保護（由 `src/__tests__/route-groups.test.tsx` 檢查）。

## 測試

- 新增 `src/__tests__/route-groups.test.tsx`：用 `fs` 遞迴列出 `src/app` 下所有路由檔（`.tsx`、`.ts`、`.jsx`、`.js`，Expo Router 都當路由），除了根 `_layout.tsx`，每個的相對路徑都要以 `(app)/` 或 `(auth)/` 開頭；失敗訊息列出放錯的檔案。
- 新增行為測試：登出狀態（secure-store 沒有 token）以 `renderRouter('./src/app', { initialUrl: '/settings' })` 開啟，看到登入頁、看不到設定頁的內容。沿用既有測試 mock secure-store 的寫法。
- 既有的 jest 測試全部通過（它們從真的 `./src/app` 渲染，網址不變）。

## 驗證

`make db-up` 之後，`make check-gen` 沒有差異、`make test` 通過、`pnpm --filter mobile lint` 通過。

## 不做

- 加 `unstable_settings` 的 anchor 讓深層連結有返回目標：現在的根 Stack 也沒有，行為維持不變。
- `.worktrees/feed`（`feat/feed-app`）的衝突：那個分支之後要繼續時再 rebase。
