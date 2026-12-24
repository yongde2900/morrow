# 設計師作品影片流 設計

日期：2026-12-18｜範圍：App 端，不動 API｜建在 `feat/feed-app`（PR #24）上

## 為什麼

使用者實機測試時希望：在設計師頁點作品，看到的是和首頁一樣上下滑的影片流，內容只有這位設計師的作品。

## 行為

- 設計師頁點一支**已發布**的作品 → 推入全螢幕影片流，從那支開始。上下滑只會出現這位設計師的作品，順序和設計師頁相同（新的在前），滑到後面自動載入下一頁。
- 播放器數量、預載範圍、滑過一半就播、暫停規則都和首頁相同（同一個 `FeedPager`）。
- 下方資訊和首頁相同（`WorkInfo`）。點設計師名字或「聯繫設計師」回到原本的設計師頁，不再開新的一頁。
- 左上角有返回鍵；沒有分頁列（這是蓋在設計師頁上的一頁），下方留白用安全區域。
- 自己的設計師頁：處理中、失敗、已下架的作品不能播，不放進影片流；點它們維持原本行為（推入 `/works/[id]`）。
- 從其他地方直接打開單支作品（`/works/[id]`）維持原本的單支播放頁。

## 做法

- **路由**：`app/designers/[id].tsx` 移到 `app/designers/[id]/index.tsx`，新增 `app/designers/[id]/works.tsx`，網址 `/designers/<id>/works?start=<workId>`。
- **資料**：頁面用 `useWorkList(id, isOwner)`（和設計師頁同一個快取，已經載過的頁直接用），只取 `status === 'published'` 的作品。
- **`FeedPager` 改由頁面提供資料**：props 加上 `source`（`works`、`fetchNextPage`、`hasNextPage`、`isFetchingNextPage`、`isLoading`、`isError`、`refetch`）和 `initialIndex`，不再在內部呼叫 `useFeed`。首頁傳 `useFeed()` 的結果，`initialIndex` 0。feature 之間不互相 import，由 `app/` 的頁面組合。
- **起始位置**：`initialIndex` 是 `start` 在已發布清單裡的位置；`current`、畫面上的那支、預載範圍都從它開始，清單直接捲到那一格（不先播第 0 支）。清單載完仍找不到 `start`（例如作品剛被下架）時，改用 `router.replace('/works/<start>')`。

## 方案

- **A. 共用 `FeedPager`，資料由頁面傳入（採用）**：播放規則只有一份，首頁的修正兩邊都拿到。
- B. 在 `features/work` 另寫一個播放器：重複整套預載和暫停規則，之後要改兩次。

## 不做

- 不改 API、不改單支作品頁。
- 不記住看到第幾支：返回設計師頁時，格子停在原本的位置就好。
- 不處理作品處理完成時清單位置位移：作者自己的清單在作品處理完成（或被下架）時會跟著變動，index 可能位移，和首頁相同，之後再處理。
