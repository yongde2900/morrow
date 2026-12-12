# 服務暫時無法使用時的畫面（M8）Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** API 無法使用時整個 App 蓋上 M8，每秒檢查一次，恢復後自動回到原畫面。

**Architecture:** `api/fetcher.ts` 判斷「服務無法使用」並透過 `configureFetcher` 註冊的 `onServiceUnavailable` 回報；新的 `features/service` 保存狀態、每秒打 `GET /v1/app/config` 檢查，並提供蓋在根 layout 上的 M8。

**Tech Stack:** Expo Router、TanStack Query、Zustand、Jest（jest-expo、expo-router/testing-library）

**Spec:** `docs/superpowers/specs/2026-12-12-service-unavailable-design.md`

## Global Constraints

- 只改 App（`apps/mobile/` 中 `src/api/gen/` 以外）和這輪的文件、`CLAUDE.md`。
- 服務無法使用 = `fetch` 丟錯、`fetcher` 自己的 **10 秒**逾時、狀態碼 **502、503、504**。500 和呼叫端自己取消的請求都不算。
- 重新連線：`GET /v1/app/config`，單次最多 **3 秒**，上一次結束後等 **1 秒**；App 在背景暫停，回到前景馬上檢查。
- M8 文案逐字：標題「暫時無法連線到 Morrow」；說明「請確認網路連線，或稍後再試。連線恢復後，會自動回到剛才的畫面。」；卡片「正在重新連線…」；沒有按鈕。外觀照畫布 `ServiceUnavailable.dc.html`（底色 `colors.ground`、logo、白卡片、轉圈）。
- 表單遇到 `ServiceUnavailableError` 顯示「連線中斷，請再試一次」。
- 分層以 `CLAUDE.md`「App 分層」為準：`features/service` 不 import 其他 feature；只有 `features/` 使用 `api/gen/`。
- commit 訊息只寫變更內容，不加署名行。
- 完成前：`make db-up`、`make check-gen`、`make test`；`pnpm --filter mobile typecheck`。

## Review Focus

- 頁面卸載時 TanStack Query 取消請求（呼叫端的 `signal` abort）不能蓋上 M8（Task 1 測試）。
- 同時有多個請求失敗：只有一個 M8、只有一個檢查迴圈在跑（Task 2 測試）。
- 502 的本文是 HTML 而不是 JSON 時仍判斷為無法使用，不丟解析錯誤（Task 1 測試）。
- auth 還在讀 token（根 layout 回傳 `null`）時 M8 仍能蓋上（Task 3 測試）。
- M8 出現又消失後，表單輸入一半的內容還在（Task 3 測試）。

---

### Task 1: `fetcher` 判斷服務無法使用

**Files:**
- Modify: `apps/mobile/src/api/fetcher.ts`、`fetcher.test.ts`、`apps/mobile/src/features/auth/errors.ts`、`errors.test.ts`、`apps/mobile/src/features/designer/errors.ts`、`errors.test.ts`

**Interfaces:**
- Produces:
  - `export class ServiceUnavailableError extends Error`（`name = 'ServiceUnavailableError'`）
  - `type FetcherHooks = { getToken: () => string | null; onUnauthorized: () => void; onServiceUnavailable: () => void }`
  - `configureFetcher(next: Partial<FetcherHooks>): void`：只覆蓋傳入的欄位。

- [x] **Step 1:** `fetcher.test.ts` 新增（`fetch` 用 `jest.fn` 替換）：
  - `fetch` 丟 `TypeError('Network request failed')` → 丟 `ServiceUnavailableError`，`onServiceUnavailable` 呼叫 1 次。
  - 狀態 502（本文 `<html>bad gateway</html>`）、503、504 → 丟 `ServiceUnavailableError`，`onServiceUnavailable` 呼叫 1 次。
  - 狀態 500（`{code:'INTERNAL',title:'x',status:500}`）→ 丟 `ApiError`（`code === 'INTERNAL'`），`onServiceUnavailable` 沒被呼叫。
  - fake timers：`fetch` 永不完成但會在收到的 `signal` abort 時 reject `AbortError` → 前進 9999ms 還沒結束，前進到 10000ms 丟 `ServiceUnavailableError`，`onServiceUnavailable` 呼叫 1 次。
  - 呼叫端傳入的 `signal` 被 abort → 丟出的錯誤 `name === 'AbortError'`，不是 `ServiceUnavailableError`，`onServiceUnavailable` 沒被呼叫。
  - `configureFetcher({ onServiceUnavailable })` 之後，原本設定的 `getToken` 仍會帶上 `Authorization`、`onUnauthorized` 仍會被呼叫。
  - `errors.test.ts`（auth、designer 各一）：`new ServiceUnavailableError()` → `'連線中斷，請再試一次'`。
- [x] **Step 2:** `pnpm --filter mobile test -- fetcher errors` 確認失敗。
- [x] **Step 3:** 實作。逾時用自己的 `AbortController`，並監聽呼叫端的 `signal` 轉傳 abort，用旗標區分是誰取消的；成功或失敗都清掉計時器。`authErrorMessage`、`designerErrorMessage` 先判斷 `ServiceUnavailableError`。
- [x] **Step 4:** `pnpm --filter mobile typecheck && pnpm --filter mobile test` 通過。
- [x] **Step 5:** Commit：`Detect an unavailable API in the fetcher`

### Task 2: `features/service`：狀態、重新連線、M8 畫面

**Files:**
- Create: `apps/mobile/src/features/service/store.ts`、`store.test.ts`、`hooks/useReconnect.ts`、`hooks/useReconnect.test.tsx`、`components/ServiceUnavailableScreen.tsx`、`components/ServiceUnavailableOverlay.tsx`、`components/ServiceUnavailableOverlay.test.tsx`
- Modify: `CLAUDE.md`（「App 分層」feature 清單加上 `service`：「`service`（服務是否可用，例如 API 無法使用時的 M8）」）

**Interfaces:**
- Consumes: `configureFetcher`、`ServiceUnavailableError`（Task 1）；`getAppConfig(options?: RequestInit)`（`@/api/gen/endpoints/app/app`）
- Produces:
  - `useServiceStatus`：Zustand store，`{ status: 'available' | 'unavailable'; markUnavailable(): void; markAvailable(): void }`，初始 `available`。
  - `initServiceStatus(): void`：`configureFetcher({ onServiceUnavailable: () => useServiceStatus.getState().markUnavailable() })`。
  - `useReconnect(): void`
  - `ServiceUnavailableOverlay(): JSX.Element | null`：`unavailable` 時回傳蓋滿畫面的 M8，並在裡面呼叫 `useReconnect()`。

- [x] **Step 1:** 測試：
  - `store.test.ts`：`initServiceStatus()` 後，`fetch` 丟 `TypeError` 的請求讓 `status` 變成 `unavailable`；`markAvailable()` 變回 `available`；連續 `markUnavailable()` 兩次狀態不變。
  - `useReconnect.test.tsx`（fake timers，包在 `QueryClientProvider`，`fetch` 是 `jest.fn`）：
    - `unavailable` 時立刻打一次 `/v1/app/config`；回 503 → 1000ms 後再打第二次（999ms 時還只有一次）。
    - 檢查卡住不回應 → 3000ms 時被取消，再過 1000ms 打下一次；任何時候進行中的檢查不超過一個。
    - 回 200 → `status === 'available'`，`queryClient.invalidateQueries` 被呼叫 1 次，之後不再打。
    - `AppState` 變成 `background` → 不再打；回到 `active` → 馬上打一次。
    - `available` 時完全不打。
  - `ServiceUnavailableOverlay.test.tsx`：`available` 時不渲染；`unavailable` 時出現三段文案（逐字）、沒有任何 `button` role；出現時呼叫 `Keyboard.dismiss`；兩次 `markUnavailable()` 只有一個 M8。
- [x] **Step 2:** 確認失敗。
- [x] **Step 3:** 實作。`ServiceUnavailableScreen` 照畫布排版（只用 `ui/theme` 的 token；轉圈用 `ActivityIndicator`，顏色 `colors.accent`）。`ServiceUnavailableOverlay` 用 `StyleSheet.absoluteFill`、`accessibilityViewIsModal`。檢查用 `getAppConfig({ signal })`，3 秒用 `AbortController` 取消。
- [x] **Step 4:** `pnpm --filter mobile typecheck && pnpm --filter mobile test` 通過。
- [x] **Step 5:** Commit：`Add the service unavailable screen with automatic reconnect`

### Task 3: 蓋在整個 App 上，整合測試與模擬器

**Files:**
- Modify: `apps/mobile/src/app/_layout.tsx`
- Create: `apps/mobile/src/__tests__/service-unavailable.test.tsx`

**Interfaces:**
- Consumes: `initServiceStatus`、`ServiceUnavailableOverlay`（Task 2）

- [x] **Step 1:** `service-unavailable.test.tsx`（照 `account-deletion.test.tsx` 的做法：`renderRouter`、假後端 `fetchMock`、mock `expo-secure-store`；fake timers）：
  - 已登入、`/v1/me` 先丟 `TypeError` → 出現「暫時無法連線到 Morrow」；假後端恢復（`/v1/app/config` 回 200、`/v1/me` 回使用者）→ 前進 1000ms 內 M8 消失，首頁出現「已登入：amy@example.com」。
  - 未登入在登入頁輸入 email `amy@example.com`，按登入時 `/v1/auth/login` 回 503 → M8 出現；恢復後 M8 消失，email 欄的值仍是 `amy@example.com`，畫面顯示「連線中斷，請再試一次」。
  - `expo-secure-store` 的 `getItemAsync` 還沒完成（auth `loading`）時呼叫 `useServiceStatus.getState().markUnavailable()` → M8 出現。
  - 500 回應不出現 M8。
- [x] **Step 2:** 確認失敗。
- [x] **Step 3:** `_layout.tsx` 在模組層 `initAuth()` 之後呼叫 `initServiceStatus()`；`QueryClientProvider` 內 `RootNavigator` 之後放 `<ServiceUnavailableOverlay />`。
- [x] **Step 4:** `pnpm --filter mobile typecheck && pnpm --filter mobile test` 通過。
- [x] **Step 5:** 模擬器（iPhone 17 Pro）：本機 API 和 Metro 用不衝突的 port（不要動 8080），登入後停掉 API → 截圖 M8；API 重新啟動 → 截圖自動回到首頁；在登入頁輸入一半時停 API 並送出 → 截圖 M8，恢復後截圖輸入仍在。截圖放 sdd workspace 的 `screens/`，結束後停掉自己啟動的程式。
- [x] **Step 6:** Commit：`Cover the whole app with the service unavailable screen`
