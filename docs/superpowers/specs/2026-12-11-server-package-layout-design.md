# 後端 package 分組設計

> 日期：2026-12-11
> 狀態：已確認（使用者決定，2026-12-11）

## 目的

`server/internal/` 底下的領域 package（`auth`、`designer`）和之後的跨領域流程 package（`account`、`enforcement`）都平鋪在同一層，看路徑分不出哪些是單一領域、哪些是跨領域流程。分層規則也只寫在 `CLAUDE.md`，違反了沒有東西會擋。

這個 PR 只做結構調整，在刪除帳號那一輪（`feat/account-deletion`）建立第一個流程 package `account` 之前合併。

## 決定

| 項目 | 決定 |
|---|---|
| 目錄 | 領域放 `server/internal/domain/<領域>/`，跨領域流程放 `server/internal/flow/<流程>/`，比照既有的 `internal/platform/<服務>/` |
| package 名稱 | 不變（`auth`、`designer`、之後的 `account`），只有 import 路徑改變 |
| 檢查 | 用 golangci-lint 的 depguard 檢查分層規則，加進 `make lint` 和 CI |
| 拆分 | 獨立 PR，不併進刪除帳號那一輪（使用者決定） |

`domain/`、`flow/` 是分組用的目錄，不是 package；`CLAUDE.md` 原本「不建立 `usecase/`、`flow/` 這類通用的集合 package」要防的是「一個 package 放進所有流程」，改寫成不會和這個結構衝突的說法。

## 結構

```
server/internal/
├── domain/       # auth、designer（之後 shop、work、social、moderation）
├── flow/         # 之後 account、enforcement；這個 PR 不建立
├── platform/     # 不變
├── handler/      # 不變
├── api/gen/      # 不變
└── apperr/       # 不變
```

`server/internal/worker/`（River 的 job，刪除帳號那一輪建立）放在 `internal/` 下，和 `handler` 同一層。

## depguard 規則

設定檔 `server/.golangci.yml`，只啟用 depguard（`linters.default: none`），不順便開其他 linter。golangci-lint 以 `go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.16.0` 執行，和 `oasdiff` 一樣不需要另外安裝。

depguard 的 `pkg` 是前綴比對，規則都寫到 package 的完整路徑。以下路徑都省略前綴 `github.com/yongde2900/morrow/server/internal/`。

| 規則 | 套用的檔案 | 不能 import |
|---|---|---|
| 領域不往上依賴 | `domain/**` | `flow`、`handler`、`api/gen`、`worker` |
| `platform` 是最底層 | `platform/**` | `domain`、`flow`、`handler`、`api/gen`、`worker` |
| 流程不碰 API 層 | `flow/**` | `handler`、`api/gen`、`worker` |
| `auth` | `domain/auth/**` | `domain/designer`、`domain/shop`、`domain/work`、`domain/social`、`domain/moderation` |
| `designer` | `domain/designer/**` | `domain/shop`、`domain/work`、`domain/social`、`domain/moderation` |
| `shop` | `domain/shop/**` | `domain/work`、`domain/social`、`domain/moderation` |
| `work` | `domain/work/**` | `domain/shop`、`domain/social` |
| `social` | `domain/social/**` | `domain/shop` |
| `moderation` | `domain/moderation/**` | `domain/auth`、`domain/designer`、`domain/shop`、`domain/work`、`domain/social` |

領域之間的規則依 `CLAUDE.md` 的依賴方向圖：每個領域只能 import 圖上它能到達（直接或間接）的領域。還不存在的領域先寫進規則，之後建立時不用再改設定。

`handler` 是唯一 import `api/gen` 的 package，這條由「領域不往上依賴」和「流程不碰 API 層」涵蓋；`cmd/` 不受限制。

## 文件更新

- `CLAUDE.md` 後端分層：寫明 `domain/`、`flow/` 的位置和 depguard 會檢查；改寫「集合 package」那一句；「完成前」加上 `make lint`。
- `docs/tech-stack.md` 第 2 節的目錄結構。
- `docs/superpowers/specs/2026-12-09-dev-workflow-and-backend-layering-design.md` 是當時的決策紀錄，不改。
