# 設計師作品影片流 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 設計師頁點已發布的作品時，用和首頁相同的影片流播放該設計師的作品。

**Spec:** `docs/superpowers/specs/2026-12-18-designer-work-feed-design.md`

## Global Constraints

- 只改 App 端（`apps/mobile/` 中 `src/api/gen/` 以外）和這兩份文件。
- feature 之間不互相 import；`features/feed` 不 import `features/work` 的 hook，由頁面組合。
- 網址：`/designers/<id>/works?start=<workId>`。
- commit 訊息不加署名行；完成前 `pnpm --filter mobile typecheck`、`test`、`lint`（用 nvm 的 Node）都通過。

## Review Focus

- `initialIndex` 不是 0 時，第一個播放的就是那支，不會先播第 0 支或閃一下第 0 支。
- 起始那支在第二頁以後（設計師頁已經載過）時，位置和預載都正確。
- 自己的頁面混有處理中、失敗的作品時，index 以已發布清單計算。
- 返回設計師頁、再點另一支時，影片流從新的那支開始（不沿用上次的位置）。
- 首頁行為完全不變。

---

### Task 1: `FeedPager` 改由頁面提供資料和起始位置

**Files:** `features/feed/components/FeedPager.tsx`（+ test）、`app/(tabs)/index.tsx`

- [x] 測試：傳入 `source` 的作品會顯示；`initialIndex` 3 時，播放器視窗、播放的那支、封面預載都從 3 開始，第 0 支的播放器從沒被要求播放；FlatList 從第 3 格開始（`initialScrollIndex` + `getItemLayout`）；`header` 照舊。
- [x] 實作：`FeedPager` 的 props 加 `source: FeedSource`（型別放在 `features/feed`，欄位同 `useFeed` 的回傳）和 `initialIndex?: number`（預設 0），移除內部的 `useFeed`。首頁頁面改成 `source={useFeed()}`。
- [x] Commit：`Let the feed pager take its works from the page`

### Task 2: 設計師作品影片流頁面

**Files:** 移動 `app/designers/[id].tsx` → `app/designers/[id]/index.tsx`；新增 `app/designers/[id]/works.tsx`（+ `src/__tests__/` 的頁面測試）

- [ ] 測試：
  - 只有已發布的作品進影片流，`initialIndex` 是 `start` 在已發布清單中的位置。
  - 點設計師名字或「聯繫設計師」會返回；不能返回時 `replace` 到 `/designers/<id>`。
  - 清單載完找不到 `start` 時 `replace('/works/<start>')`。
  - 返回鍵存在。
  - 離開焦點時暫停（`active` 用 `useIsFocused`）。
- [ ] 實作：頁面用 `useWorkList(id, isOwner, !userLoading)`，用 `useMemo` 過濾出已發布的作品，組成 `FeedSource` 傳給 `FeedPager`。`isError` 為 false，`refetch` 為 no-op。`bottomInset` 是安全區域加 8；`header` 放返回鍵（樣式同 `WorkPlayer` 的返回鍵）。清單載入中顯示和首頁相同的載入狀態。
- [ ] Commit：`Play a designer's works as a feed`

### Task 3: 設計師頁改用影片流

**Files:** `app/designers/[id]/index.tsx`（+ test）

- [ ] 測試：點已發布的作品 push `/designers/<id>/works?start=<workId>`；點處理中、失敗、已下架的作品維持 push `/works/<workId>`。
- [ ] 實作：`WorkGrid` 的 `onOpen` 依作品狀態決定路由（頁面查 `list.works` 找狀態；`WorkGrid` 不改）。
- [ ] Commit：`Open published works from the designer page as a feed`

### 收尾

- [ ] reviewer 審查整個分支。
- [ ] `make check-gen && make test && pnpm --filter mobile lint` 通過。
- [ ] 模擬器：從設計師頁點第 3 支 → 從第 3 支開始播，上下滑只有這位設計師的作品，點設計師名字回到設計師頁。
- [ ] 開 App PR（base `feat/feed-app`）。
