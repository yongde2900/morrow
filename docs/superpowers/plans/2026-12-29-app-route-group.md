# 登入後的頁面收進 (app) 群組 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 登入後才能看的頁面移到 `src/app/(app)/`，根 layout 只守 `(app)` 和 `(auth)` 兩個群組，並用測試確保每個路由檔都在其中一個群組裡。

**Architecture:** 用 `git mv` 搬檔案（內容不改，群組名不進網址）；新增 `(app)/_layout.tsx` 放巢狀 `Stack` 和 `works/new`、`works/edit/[id]` 的手勢設定；根 layout 的 `Stack.Protected` 只列兩個群組。

**Tech Stack:** Expo Router 58（`Stack.Protected`）、jest、`expo-router/testing-library`。

設計：`docs/superpowers/specs/2026-12-29-app-route-group-design.md`。

## Global Constraints

- 只改 App 端（`apps/mobile/` 中 `src/api/gen/` 以外），加上 `CLAUDE.md`「App 分層」一項；不改 server、不改 `api/openapi.yaml`。
- 頁面檔用 `git mv` 搬移，內容不改；網址、`router.push`／`href` 的路徑、測試的 `initialUrl` 不變。
- 根 layout 除了 `Stack.Protected` 的內容，其他部分（`initAuth`、`hydrate`、loading 時回 `null`、`ServiceUnavailableOverlay`、`GestureHandlerRootView`）不變。
- commit 訊息只寫變更內容，不加 `Co-Authored-By` 或其他署名行。
- 完成前 `make db-up`，再跑 `make check-gen`、`make test`、`pnpm --filter mobile lint`。Node 版本以 `.nvmrc` 為準。

---

### Task 1: 搬進 (app) 群組，加上路由群組測試

**Files:**
- Create: `apps/mobile/src/__tests__/route-groups.test.tsx`
- Create: `apps/mobile/src/app/(app)/_layout.tsx`
- Move（`git mv`）: `apps/mobile/src/app/{(tabs),account,designer,designers,settings,works}` → `apps/mobile/src/app/(app)/`
- Modify: `apps/mobile/src/app/_layout.tsx`
- Modify（只改 import 路徑）: `apps/mobile/src/__tests__/{designer-page-open-work,feed,workScreen,tabs,designer,designer-page,designer-works-feed}.test.tsx`
- Modify: `CLAUDE.md`（「App 分層」的 `app/` 一項）

**Interfaces:**
- Consumes: 無。
- Produces: 無（App 內部結構）。

- [ ] **Step 1: 寫失敗的測試**

建立 `apps/mobile/src/__tests__/route-groups.test.tsx`：

```tsx
import { readdirSync } from 'node:fs';
import { join, relative, sep } from 'node:path';

import { renderRouter, screen } from 'expo-router/testing-library';

import { useAuthStore } from '@/features/auth/store';

jest.mock('expo-secure-store', () => ({
  getItemAsync: jest.fn(async () => null),
  setItemAsync: jest.fn(async () => undefined),
  deleteItemAsync: jest.fn(async () => undefined),
}));
jest.mock('react-native-safe-area-context', () => require('react-native-safe-area-context/jest/mock').default);

const appDir = join(__dirname, '..', 'app');

// routeFiles 回傳 src/app 底下所有 .tsx 的相對路徑，分隔符一律用 /。
function routeFiles(dir: string): string[] {
  return readdirSync(dir, { withFileTypes: true }).flatMap((entry) => {
    const path = join(dir, entry.name);
    if (entry.isDirectory()) {
      return routeFiles(path);
    }
    return entry.name.endsWith('.tsx') ? [relative(appDir, path).split(sep).join('/')] : [];
  });
}

describe('route groups', () => {
  it('puts every route under (app) or (auth) so the root layout protects it', () => {
    const outside = routeFiles(appDir).filter(
      (file) => file !== '_layout.tsx' && !file.startsWith('(app)/') && !file.startsWith('(auth)/'),
    );
    expect(outside).toEqual([]);
  });

  it('shows the login screen instead of a signed-in page when signed out', async () => {
    global.fetch = jest.fn(async () => new Response('{}', { status: 200 })) as unknown as typeof fetch;
    useAuthStore.setState({ status: 'loading', token: null });

    await renderRouter('./src/app', { initialUrl: '/settings' });

    expect(await screen.findByText('歡迎回來')).toBeTruthy();
    expect(screen.queryByText('帳號')).toBeNull();
    await screen.unmount();
  });
});
```

（`歡迎回來` 是 `src/app/(auth)/login.tsx` 的標題；`帳號` 是設定頁 `SettingsList` 的段落標題。）

- [ ] **Step 2: 跑測試確認失敗**

Run: `pnpm --filter mobile exec jest src/__tests__/route-groups.test.tsx`
Expected: 第一個測試 FAIL，`outside` 列出 `(tabs)/…`、`account/delete.tsx`、`designer/…`、`designers/…`、`settings/…`、`works/…`。第二個測試在現在的清單下應該 PASS（`settings/index` 已在清單裡），它守的是搬移之後的行為。

- [ ] **Step 3: 搬檔案**

```bash
cd apps/mobile/src/app
mkdir '(app)'
git mv '(tabs)' account designer designers settings works '(app)/'
```

- [ ] **Step 4: 新增 `(app)/_layout.tsx`**

`apps/mobile/src/app/(app)/_layout.tsx`：

```tsx
import { Stack } from 'expo-router';

// 登入後才能看的頁面；根 layout 只在登入時開放這個群組。
export default function AppLayout() {
  return (
    <Stack screenOptions={{ headerShown: false }}>
      {/* iOS 26 的整頁滑動返回會搶走封面進度條往右的拖曳；左緣滑動返回仍然可用。 */}
      <Stack.Screen name="works/new" options={{ fullScreenGestureEnabled: false }} />
      <Stack.Screen name="works/edit/[id]" options={{ fullScreenGestureEnabled: false }} />
    </Stack>
  );
}
```

- [ ] **Step 5: 改根 layout**

`apps/mobile/src/app/_layout.tsx` 的 `return (<Stack …>…</Stack>)` 換成：

```tsx
  return (
    <Stack screenOptions={{ headerShown: false }}>
      <Stack.Protected guard={status === 'signedIn'}>
        <Stack.Screen name="(app)" />
      </Stack.Protected>
      <Stack.Protected guard={status === 'signedOut'}>
        <Stack.Screen name="(auth)" />
      </Stack.Protected>
    </Stack>
  );
```

檔案其他部分不改。

- [ ] **Step 6: 修正測試的 import 路徑**

這些測試直接 import 頁面檔，路徑要加上 `(app)/`（只改 import，不改測試內容）：

| 測試檔 | 原本 | 改成 |
|---|---|---|
| `designer-page-open-work.test.tsx` | `@/app/designers/[id]` | `@/app/(app)/designers/[id]` |
| `feed.test.tsx` | `@/app/(tabs)/index` | `@/app/(app)/(tabs)/index` |
| `workScreen.test.tsx` | `@/app/works/[id]` | `@/app/(app)/works/[id]` |
| `tabs.test.tsx` | `@/app/(tabs)/_layout` | `@/app/(app)/(tabs)/_layout` |
| `designer.test.tsx` | `@/app/designer/application`、`@/app/designer/apply`、`@/app/(tabs)/me` | `@/app/(app)/designer/application`、`@/app/(app)/designer/apply`、`@/app/(app)/(tabs)/me` |
| `designer-page.test.tsx` | `@/app/designer/contact`、`@/app/designers/[id]` | `@/app/(app)/designer/contact`、`@/app/(app)/designers/[id]` |
| `designer-works-feed.test.tsx` | `@/app/designers/[id]/works` | `@/app/(app)/designers/[id]/works` |

改完確認沒有漏：`grep -rn "@/app/" apps/mobile/src | grep -v "^apps/mobile/src/app/" | grep -v "@/app/(app)/\|@/app/(auth)/"` 沒有輸出。

- [ ] **Step 7: 更新 `CLAUDE.md`**

「App 分層」把

```markdown
- **`app/`**：Expo Router 頁面，只負責組合 feature。
```

換成

```markdown
- **`app/`**：Expo Router 頁面，只負責組合 feature。登入後才能看的頁面放 `app/(app)/`，登出狀態的頁面放 `app/(auth)/`；根 layout 只守這兩個群組，新頁面放對資料夾就受保護（`src/__tests__/route-groups.test.tsx` 檢查每個路由檔都在其中一個群組裡）。
```

- [ ] **Step 8: 跑測試確認通過**

Run: `pnpm --filter mobile exec jest`
Expected: 全部通過（含 `route-groups.test.tsx` 兩個測試）。

Run: `pnpm --filter mobile typecheck && pnpm --filter mobile lint`
Expected: 都通過。（`typecheck` script 若名稱不同，看 `apps/mobile/package.json` 的 scripts。）

- [ ] **Step 9: Commit**

```bash
git add -A apps/mobile/src CLAUDE.md
git commit -m "Move signed-in pages into the (app) route group and guard only the groups"
```

---

### 最終驗證

- [ ] `make db-up`
- [ ] `make check-gen`：結束碼 0。
- [ ] `make test`：結束碼 0。
- [ ] `pnpm --filter mobile lint`：結束碼 0。
