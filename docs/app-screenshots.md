# App PR 的模擬器截圖

每個 App PR 都要附模擬器截圖：在 iOS 模擬器上跑這個分支的 App，接上本機 server，把這次新增或改變的每個畫面、每種狀態截下來，放進 PR 描述的「模擬器測試」一節。這份文件說明怎麼開 App、怎麼操作模擬器、截圖放在哪裡。

## 需要的工具

- Xcode 和 iOS 模擬器（目前用 iPhone 18 Pro / iOS 27.3）。`xcrun simctl list devices` 找到裝置的 UDID。
- [`axe`](https://github.com/cameroncooke/AXe)：從命令列點擊、輸入、讀取畫面上的無障礙元素。
- `jq`、`ffmpeg`（產生測試影片）。
- 模擬器裝好 Expo Go。

## 開 App

server 用這輪的 server 分支（兩端的功能）或 main（只改 App 的功能），App 用 App 分支，各自在自己的 worktree 執行。

1. 把根目錄的 `.env` 複製到兩個 worktree（`make` 讀的是 worktree 自己的 `.env`）。影片相關的畫面需要 `VIDEO_HOST=cloudflare` 和 signing key（見 `docs/cloudflare-stream.md`）。
2. server 的 worktree：`make db-up`、`make migrate`，再分別在背景執行 `make api` 和 `make worker`。等 `curl -s -o /dev/null localhost:8080/v1/app/config` 成功。
3. App 的 worktree：`cd apps/mobile && CI=1 ../../node_modules/.bin/expo start --port 8081`。等 `curl -s localhost:8081/status` 回 `packager-status:running`。
4. 開模擬器：`xcrun simctl boot <UDID>; open -a Simulator`。開 App：`xcrun simctl openurl <UDID> "exp://127.0.0.1:8081"`，等第一次打包完成（約 20 秒）。換分支後重開時先 `xcrun simctl terminate <UDID> host.exp.Exponent`。

測試帳號用本機資料庫裡的帳號；需要設計師時，用 App 註冊、申請設計師，再 `make designer-approve id=<id>` 核准。

## 操作模擬器

把下面的函式存成 scratchpad 裡的 `sim.sh`，`. sim.sh` 之後使用（`U` 換成自己的 UDID，`S` 換成存截圖的目錄）：

```sh
U=<UDID>
S=<截圖目錄>
ui() { axe describe-ui --udid $U 2>/dev/null; }
# labels：列出畫面上的元素（類型、無障礙標籤、座標）
labels() { ui | jq -r '.. | objects | select(.AXLabel? and .type!="Group" and .type!="Slider") | "\(.type)\t\(.AXLabel)\t\(.frame.x|floor),\(.frame.y|floor)"' | awk '!seen[$0]++'; }
# tapl "<標籤>" [第幾個]：點無障礙標籤是這個值的元素
tapl() { local f; f=$(ui | jq -c --arg l "$1" '[.. | objects | select(.AXLabel? == $l and .type!="StaticText") | .frame] | .['"${2:-0}"']'); [ "$f" = null ] && { echo "找不到: $1"; return 1; }; axe tap --udid $U -x $(echo $f | jq '.x+.width/2') -y $(echo $f | jq '.y+.height/2') >/dev/null; sleep 1.5; }
# shot <名稱>：截圖存成 $S/<名稱>.png
shot() { xcrun simctl io $U screenshot $S/$1.png >/dev/null 2>&1; echo $S/$1.png; }
```

- 用 `labels` 找元素，用 `tapl` 點；按鈕都有無障礙標籤，不要猜座標。
- 輸入文字：先 `tapl` 點輸入框，再 `axe type '<文字>' --udid $U`。`axe type` 只能輸入鍵盤上有的字元，不能輸入中文，測試資料用英文。
- 捲動：`axe swipe --udid $U --start-x 100 --start-y 600 --end-x 100 --end-y 150 --duration 0.8`。鍵盤開著時先點空白處收起來，不然捲不動。
- 系統畫面（相簿選擇器、權限提示）不在 `describe-ui` 裡：先 `shot` 截圖看位置，再用 `axe tap -x -y` 點。截圖是 3 倍解析度，座標要除以 3。
- 每一步做完先 `shot` 確認畫面，再進下一步。
- 畫面右下角的藍色齒輪是 Expo Go 的開發選單，截圖裡有它沒關係。

## 測試資料

- 上傳影片：用 ffmpeg 產生直式影片，加進模擬器相簿：

  ```sh
  ffmpeg -y -f lavfi -i "testsrc2=size=720x1280:rate=30:duration=5" -f lavfi -i "sine=frequency=440:duration=5" -c:v libx264 -pix_fmt yuv420p -c:a aac -shortest test.mp4
  xcrun simctl addmedia <UDID> test.mp4
  ```

- 轉檔結果：本機收不到 Cloudflare 的 webhook 時，作品建立 10 分鐘後，worker 每 5 分鐘的對帳會補上結果；要馬上看到就照 `docs/cloudflare-stream.md` 開 tunnel。
- 下架、恢復作品等管理員操作用 `make work-hide`、`make work-unhide`。

## 截圖放哪裡

截圖不 commit 進功能分支。每個 App PR 一個 `pr-assets/<主題>` 分支，只有一個沒有 parent 的 commit，裡面只放截圖：

```sh
A=<截圖目錄>
tree=$(for f in $A/*.png; do printf '100644 blob %s\t%s\n' "$(git hash-object -w "$f")" "$(basename "$f")"; done | git mktree)
c=$(git commit-tree "$tree" -m "PR assets: <主題>")
git push origin "$c:refs/heads/pr-assets/<主題>"
```

推送偶爾會失敗而且沒有錯誤訊息，同一個指令再推一次。

檔名用 `01-<畫面>.png` 依操作順序編號。PR 描述用 commit 的 raw 網址（不用分支名，之後分支被改也不會換圖），寬度 220，三張一列：

```markdown
### 模擬器測試（YYYY-MM-DD）

模擬器 iPhone 18 Pro / iOS 27.3。App 是這個分支，server 是 `<分支>`（API 加上 worker），`VIDEO_HOST=<local 或 cloudflare>`。測試資料：<帳號和作品>。

| <說明> | <說明> | <說明> |
|---|---|---|
| <img src="https://raw.githubusercontent.com/yongde2900/morrow/<commit>/01-xxx.png" width="220"> | … | … |
```

## 要截哪些

- 這次新增或改變的每個畫面，以及每種狀態（例如空的、載入中、錯誤、各種作品狀態）。
- 走一次主要流程，每一步截一張，讓看 PR 的人不用跑 App 也看得出流程。
- 改到的畫面如果和畫布有差異，在說明裡寫出來。
