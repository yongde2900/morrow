# 後端 package 分組設計

> 日期：2026-12-11
> 狀態：已確認（使用者決定，2026-12-11）

## 目的

`server/internal/` 底下的領域 package（`auth`、`designer`）和之後的跨領域流程 package（`account`、`enforcement`）都平鋪在同一層，看路徑分不出哪些是單一領域、哪些是跨領域流程。

這個 PR 只做結構調整，在刪除帳號那一輪（`feat/account-deletion`）建立第一個流程 package `account` 之前合併。

## 決定

| 項目 | 決定 |
|---|---|
| 目錄 | 領域放 `server/internal/domain/<領域>/`，跨領域流程放 `server/internal/flow/<流程>/`，比照既有的 `internal/platform/<服務>/` |
| package 名稱 | 不變（`auth`、`designer`、之後的 `account`），只有 import 路徑改變 |
| 檢查 | 不加工具檢查。每一層能 import 什麼，明確列在 `CLAUDE.md`（使用者決定：不用 depguard） |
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

## `CLAUDE.md` 的 import 規則

在「後端分層」加一張表，明確列出每一層能 import 的 package（路徑省略前綴 `github.com/yongde2900/morrow/server/internal/`）：

| package | 可以 import | 不可以 import |
|---|---|---|
| `domain/<領域>` | 依賴方向圖上它能到達的領域、`platform/*`、`apperr` | `flow/*`、`handler`、`api/gen`、`worker`、圖上到不了的領域 |
| `flow/<流程>` | 任何 `domain/*`、`platform/*`、`apperr` | `handler`、`api/gen`、`worker`、其他 `flow/*` |
| `handler` | `domain/*`、`flow/*`、`platform/*`、`api/gen`、`apperr` | `worker` |
| `worker` | `domain/*`、`flow/*`、`platform/*`、`apperr` | `handler`、`api/gen` |
| `platform/*` | 其他 `platform/*` | `domain/*`、`flow/*`、`handler`、`api/gen`、`worker` |
| `cmd/*` | 任何 package | — |

各領域可以 import 的領域（依依賴方向圖，直接或間接到達的都算）：

| 領域 | 可以 import 的領域 |
|---|---|
| `auth` | 無 |
| `designer` | `auth` |
| `shop` | `designer`、`auth` |
| `work` | `designer`、`auth`、`moderation` |
| `social` | `work`、`designer`、`auth`、`moderation` |
| `moderation` | 無 |

`flow` 之間不互相 import（我的決定：流程之間需要共用時，把共用的部分放回領域）。

`worker` 和 `handler` 一樣是外部事件的入口（River 的工作），只負責收到工作後呼叫 `Service`，不放商業邏輯。只跟一個領域有關的工作直接呼叫該領域；跨領域的工作呼叫 `flow`（使用者確認，2026-12-11）。River 的分工：

- 工作的參數型別（`JobArgs`）放在發起工作的領域或流程 package，讓它能在自己的交易裡排工作，不必 import `worker`。
- 執行工作的程式（`Worker` 實作）放在 `worker`，import 參數型別，呼叫對應的 `Service`。

這段和兩張表一起寫進 `CLAUDE.md`。

## 文件更新

- `CLAUDE.md` 後端分層：寫明 `domain/`、`flow/` 的位置；加上上面兩張 import 規則表；改寫「集合 package」那一句。
- `docs/tech-stack.md` 第 2 節的目錄結構。
- `docs/superpowers/specs/2026-12-09-dev-workflow-and-backend-layering-design.md` 是當時的決策紀錄，不改。
