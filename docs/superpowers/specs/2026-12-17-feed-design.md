# 影片流

> 日期：2026-12-17
> 狀態：設計確定

開發順序 #9（`docs/tech-stack.md` §10）。兩端都要改：先 server PR，CI 通過後從 server 分支開 `feat/feed-app` 做 App PR。畫面：[Morrow App 介面設計](https://claude.ai/artifact/TGh3UM5pq6hdryEefizz8E) 的「01 短影音首頁」（刪減後）。

## 為什麼

作品已經能上傳和發布，但顧客只能從設計師頁一支一支點開。Morrow 的主要體驗是上下滑的短影音，顧客從影片認識設計師，再進設計師頁聯繫。現在 App 打開是暫時的首頁，沒有影片流。

這一輪先把影片流和滑動體驗做對：§6 的效能要求（只播一支、預載下一支、播放器數量有上限、先顯示封面）在這輪驗收。「推薦」先依發布時間排序，排序規則留到 #19。

## 範圍

| 這一輪做 | 先不做（等哪一項） |
|---|---|
| 底部分頁列：「首頁」「我的」 | 「探索」分頁（#20 附近地點、#21 搜尋時加入）；「預約」分頁（不在 MVP） |
| 首頁是影片流：上下滑、一次一支，「推薦」依發布時間由新到舊 | 「追蹤」分頁（#16）；推薦排序（#19） |
| 「我的」先放暫時首頁原有的入口：申請設計師、我的設計師頁、上傳、登出、刪除帳號 | 畫布 06 的正式內容、設定頁（#10） |
| 每支影片下方平常只顯示設計師名字和一行描述；輕觸後原地展開完整資訊：完整描述、標籤、服務卡片（「聯繫設計師」按鈕） | 店家和地區那一行（#12）；喜歡、收藏（#17）；分享（#22） |
| 點設計師名字或「聯繫設計師」，進入既有的設計師頁 | |
| 固定 3 個播放器、先顯示封面、一次手勢只前進一支 | |
| 影片流滑到底時顯示「沒有更多影片了」；沒有任何作品時顯示空狀態 | |

還沒做的功能（追蹤、喜歡、收藏、分享）畫面上先不顯示，做到時再加（使用者決定）。

## 做法的選擇

**App 外框**（使用者選 A）：

| 做法 | 取捨 |
|---|---|
| **A. 底部分頁列：首頁＋我的（採用）** | 照畫布，最接近最終樣子；「我的」先放暫時入口，#10 只要換內容 |
| B. 影片流全螢幕，角落放按鈕進暫時入口頁 | 分頁列留給 #10，但角落按鈕之後要丟掉 |
| C. 保留暫時首頁，加「看影片」入口 | 外框不動，但影片流不是 App 打開的畫面 |

**服務卡片**（使用者選 A）：畫布是「立即預約」，MVP 不做預約。

| 做法 | 取捨 |
|---|---|
| **A. 按鈕改「聯繫設計師」，進設計師頁（採用）** | 用設計師頁既有的聯繫列聯絡；對應 §8 的指標「點擊聯繫方式的比例」 |
| B. 和現在的播放頁一樣，沒有按鈕 | 要聯絡得先點設計師名字，不明顯 |
| C. 整張卡片可以點 | 看不出可以點 |

**影片下方的資訊**：畫布 01 的資訊太多，會蓋住影片。平常只留設計師名字和一行描述（使用者選擇，不留「聯繫設計師」），輕觸後展開。

| 展開方式 | 取捨 |
|---|---|
| **A. 原地往上展開（採用）** | 和短影音 App 的習慣一致，影片繼續播、不縮小；內容很長時要限制高度 |
| B. 從下方彈出半頁面板 | 內容多時好排版，但要多做面板和關閉手勢，影片被縮到上半部 |

**播放器**（使用者選 A）：

| 做法 | 取捨 |
|---|---|
| **A. 固定 3 個播放器輪流用（採用）** | 播放器數量固定，記憶體不隨滑動增加；下一支在滑到前已經在緩衝。要自己管「哪個播放器放哪一支」，寫成純函式測試 |
| B. 每一格自己建播放器，靠清單回收限制數量 | 程式最簡單；但數量和預載時機由清單回收決定，難以保證上限；反覆建立、釋放原生播放器是記憶體上升最常見的原因 |
| C. 只有 1 個播放器，滑到哪支換哪支 | 沒有預載，每次滑都要等緩衝，不符合 §6 |

## Server

### API（要登入）

`GET /v1/feed`：參數 `cursor`（沿用 `#/components/parameters/Cursor`），回傳 `WorkPage`，每頁 30 個，和設計師作品清單一樣。tag 用新的 `feed`，orval 產生在 `endpoints/feed/`。規格只新增，向下相容。

### work 領域

`Service.Feed(ctx, cursor string) (*Page, error)`：

- 條件：`status = 'published' AND owner_hidden_at IS NULL`（和 `ListPublished`、`Get` 相同的公開條件）。
- 排序：`published_at DESC, id DESC`。游標編 `(published_at, id)`，沿用 `encodeCursor`／`decodeCursor`（格式相同，代表的時間欄位不同）；格式不對回 `ErrInvalidCursor`。
- 一頁有多位設計師：`details` 需要的設計師用 designer 新增的 `Service.DesignersByID(ctx, ids []uuid.UUID) (map[uuid.UUID]Designer, error)` 一次取出，寫法比照 `ServiceItemsByID`（沒有 ids 時不查詢）。work 本來就依賴 designer，不違反依賴方向。

### 資料

新的 migration 加部分索引，讓每一頁都只走索引：

```sql
CREATE INDEX works_feed ON works (published_at DESC, id DESC)
  WHERE status = 'published' AND owner_hidden_at IS NULL;
```

### handler

新增 `GetFeed`，`Work` 的轉換（含 `coverUrl`、`playbackUrl`）沿用設計師作品清單。

## App

### 路由與外框

- 新增 `app/(tabs)/_layout.tsx`，用 Expo Router 的 `Tabs`（JS 分頁列）做底部分頁列；分頁列透明、`position: 'absolute'`，畫面（影片）延伸到分頁列底下，首頁用 `useBottomTabBarHeight()` 讓作品資訊避開分頁列，我的頁加同樣高度的底部 padding；圖示只是裝飾，對 VoiceOver 隱藏，按鈕只讀「首頁」「我的」：`(tabs)/index.tsx`（首頁＝影片流）、`(tabs)/me.tsx`（我的）。
- 暫時首頁 `app/index.tsx` 的內容（`DesignerEntry`、登出、刪除帳號）搬到 `me.tsx`，註明是暫時入口，#10 做正式內容。
- 其他頁面（設計師頁、作品播放頁、上傳、申請、刪除帳號等）維持在根 `Stack`，進入時蓋住分頁列。根 `_layout.tsx` 已登入的那一組把 `index` 換成 `(tabs)`。

### `features/feed/`

| 檔案 | 內容 |
|---|---|
| `hooks/useFeed.ts` | `useInfiniteQuery` 包 orval 的 `getFeed`，寫法比照 `useWorkList`；剩 5 支時載入下一頁 |
| `slots.ts` | 純函式 `assignSlots(currentIndex, workIds)`：3 個播放器各放第幾支（`currentIndex - 1`、`currentIndex`、`currentIndex + 1`，超出範圍的不放）。槽位是 `index % 3`，前後滑動時還在範圍內的影片不換播放器。另有換影片的序號規則：每次換影片記序號，完成時序號已經不是最新的就不採用 |
| `hooks/usePlayerPool.ts` | 建 3 個 `VideoPlayer`，依 `assignSlots` 呼叫 `replaceAsync`。只有目前這支播放（`loop`），其他兩支暫停並回到開頭 |
| `components/FeedPager.tsx` | `FlatList`，一格一個畫面高；`snapToInterval`、`disableIntervalMomentum`（一次手勢只前進一支）、`decelerationRate="fast"`。目前這支在 `onMomentumScrollEnd` 才確定，滑動停下來才播放 |
| `components/FeedItem.tsx` | 底層是封面（`expo-image`）；這一格分到播放器時疊上 `VideoView`，`onFirstFrameRender` 後淡入。點畫面切換播放、暫停 |
| `hooks/useCoverPrefetch.ts` | 預先把目前這支後面 5 支的封面載進快取（`Image.prefetch`，`memory-disk`），每個網址只要求一次。快速連滑時格子才掛載再下載封面會來不及，露出深色底（2026-12-18 實機發現） |
| `components/FeedEnd.tsx` | 最後一格「沒有更多影片了」；沒有作品時的空狀態 |

畫面上正對著的不是目前這支時（滑動途中，不等停下來）就暫停；拖一點又彈回來則繼續播（2026-12-18 實機發現：快速長滑時第一支一直播到停下來才換）。

動態不支援點狀態列回到最上面（`scrollsToTop={false}`）：點了會跳到第一支，而中間那支還在播（2026-12-18 實機發現）。

暫停：切到「我的」、進入其他頁面（`useIsFocused`）、App 進入背景（`AppState`）時暫停，回來時繼續播目前這支。

作品播放頁（`WorkPlayer`）同樣有 `active`：從它推進設計師頁時頁面被蓋住就暫停，返回後繼續播，除非使用者先點了暫停；App 進入背景也暫停（2026-12-18 實機發現：推進設計師頁後影片還在播）。

### 影片上的資訊

feature 之間不互相 import：`FeedPager` 接受頁面傳入的 `renderOverlay(work)`，由 `(tabs)/index.tsx` 組合。

從 `WorkPlayer` 抽出 `features/work/components/WorkInfo.tsx`，有收合和展開兩種狀態：

- **收合**（預設）：設計師名字、描述的第一行（超過以「…」截斷）。沒有描述時第二行顯示標籤（一行，超過截斷）；描述和標籤都沒有時只有名字。
- **展開**：輕觸資訊區（名字以外的地方）後原地往上展開，顯示完整描述、標籤、服務卡片；服務卡片有「聯繫設計師」按鈕（`onContact`）。資訊區底下加由透明到深色的漸層，讓文字在亮的影片上也看得清楚。內容超過畫面高度的一半時，資訊區內可以捲動。展開時影片繼續播。
- **收回**：再輕觸資訊區、或滑到別支影片時收回（換到別支一律從收合開始）。
- 點名字、點「聯繫設計師」都進 `/designers/{userId}`；輕觸影片其他地方仍然是播放、暫停。
- 只有名字、沒有其他可展開的內容時，資訊區不能點。
- 沒有關聯服務時展開後不顯示服務卡片。

`WorkPlayer` 改用 `WorkInfo`，作品播放頁的資訊也變成收合、展開，兩處一致。

### 錯誤與載入

- 第一頁載入中：轉圈。
- 第一頁失敗：`ScreenMessage` 加重試；API 完全連不上時由既有的 M8 蓋上。
- 下一頁失敗：停在最後一支，滑到底時再試。
- 單支影片播放失敗（`player.status === 'error'`）：留在封面，顯示「影片暫時無法播放」，不影響繼續滑。

## 驗證

- server：`make test` 涵蓋只回傳已發布、不回傳刪除中帳號的作品、依發布時間排序、同時間依 id、分頁不重複不遺漏、游標格式錯誤回 `INVALID_CURSOR`；`DesignersByID`；handler 用 `httptest`。
- App：Jest 涵蓋
  - `slots`：往下、往上、頭尾邊界、快速連續滑 N 次後分配正確、晚到的舊結果不採用。
  - `usePlayerPool`（mock `expo-video`）：固定 3 個播放器、只有目前這支播放、換影片的呼叫正確。
  - `FeedPager`、`FeedItem`：停下來才播放、第一幀前顯示封面、滑到底的結尾格、空狀態、錯誤狀態。
  - `WorkInfo`：預設收合只有名字和一行描述；沒有描述時顯示標籤；輕觸展開、再輕觸收回；換作品時回到收合；只有名字時不能點；點名字、點「聯繫設計師」呼叫對應的 callback；沒有服務時不顯示卡片。
  - 「我的」：原本首頁的入口和測試搬過去，行為不變。
- 實機（iPhone Release 版，§6）：滑動流暢不掉幀；預載過的影片停下來馬上播；連續滑 100 支記憶體不一直上升、不閃退；快速連續滑 30 支以上，不播錯影片、不出現黑畫面。PR 附錄影或截圖。
- 模擬器（`VIDEO_HOST=local`）：上傳幾支作品 → 出現在影片流最上面 → 點名字、「聯繫設計師」進設計師頁 → `make work-hide` 後從影片流消失。

## 留給實作者

- App 的第一個任務先在實機做小原型，確認 RN 0.88 的 iOS 上 `disableIntervalMomentum` 讓一次手勢只前進一支。不行時改成在 `onScrollEndDrag` 依手勢方向 `scrollToIndex` 到相鄰的一格，並在 spec 記下結果。
  - 結果（2026-12-17，iPhone、iOS 27.2.1、Release 版）：可行，一次手勢只前進一格，停下來都對齊格子，不需要備案。連續快速滑時，上一次還沒停下就接著滑，中途不會觸發 `onMomentumScrollEnd`，「目前這支」在最後停下時才一次換過去；中間經過的影片只閃過封面，停下的那支沒有預載，先顯示封面再播放。這符合「停下來才播放、先顯示封面」，不另外處理。
- 淡入的時間長度、空狀態和結尾格的文案。

- 原生分頁列已依使用者要求，於 2026-12-18 換成 JS 分頁列，之後同日再改成透明、浮在畫面上（影片延伸到分頁列底下）。

以下是寫設計文件時由我（Claude）決定、沒有和使用者逐一確認的地方：`GET /v1/feed` 的路徑和 `feed` tag、部分索引、`DesignersByID`、剩 5 支時載入下一頁、作品播放頁也加「聯繫設計師」並改成收合／展開、單支播放失敗的處理；收合時沒有描述改顯示標籤、只有名字時不能點、展開內容超過半個畫面時捲動、換作品一律回到收合。
