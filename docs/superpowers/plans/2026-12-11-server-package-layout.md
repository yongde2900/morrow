# 後端 package 分組 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 把領域 package 搬到 `server/internal/domain/`，預留 `server/internal/flow/`，並在 `CLAUDE.md` 明確列出每一層能 import 的 package。

**Architecture:** 只改目錄和 import 路徑，package 名稱與程式行為不變。分層規則不加工具檢查，寫成 `CLAUDE.md` 裡的兩張表（使用者決定）。

**Tech Stack:** Go 1.27。

**Spec:** `docs/superpowers/specs/2026-12-11-server-package-layout-design.md`

## Global Constraints

- module 路徑：`github.com/yongde2900/morrow/server`；下文的路徑都省略前綴 `github.com/yongde2900/morrow/server/internal/`。
- 搬移用 `git mv`，保留檔案歷史。
- package 名稱不變（`auth`、`designer`）；除了 import 路徑，不改任何程式碼。
- `CLAUDE.md` 的兩張 import 規則表照 spec「`CLAUDE.md` 的 import 規則」一字不差照抄。
- commit 訊息只寫變更內容，不加署名行。
- 完成前：`make db-up`、`make check-gen`、`make test` 都要通過。

## Review Focus

- 搬移後還有舊路徑殘留（程式、測試、`go:generate` 註解、文件）：`grep -rn 'internal/auth"\|internal/designer"'` 應該沒有結果。
- 搬移後現有的 import 符合新寫的規則表（例如 `handler` 測試用到 `platform/*/…test`，表上要允許）。
- `CLAUDE.md` 改寫「集合 package」那句之後，和 `domain/`、`flow/` 目錄不互相矛盾。
- `CLAUDE.md` 裡指向舊路徑的文字（例如「實作放在 `platform/<服務>/`」以外，提到領域位置的句子）都跟著更新。

---

### Task 1: 搬移領域 package

**Files:**
- Move: `server/internal/auth/` → `server/internal/domain/auth/`
- Move: `server/internal/designer/` → `server/internal/domain/designer/`
- Modify: 所有 import `internal/auth`、`internal/designer` 的檔案（目前是 `server/cmd/apisrv/main.go`、`server/cmd/designer-review/main.go`、`server/cmd/designer-review/main_test.go`、`server/internal/handler/{auth,designer,handler,handler_test,middleware,router}.go`，以及兩個 package 內互相引用的檔案）
- Modify: `CLAUDE.md`「後端分層」、`docs/tech-stack.md` 第 2 節目錄結構

**Interfaces:**
- Produces: import 路徑 `internal/domain/auth`、`internal/domain/designer`；`internal/flow/` 這個 PR 不建立（沒有 package 的空目錄不進 git）。

- [ ] **Step 1: 搬移**

```bash
mkdir -p server/internal/domain
git mv server/internal/auth server/internal/domain/auth
git mv server/internal/designer server/internal/domain/designer
```

- [ ] **Step 2: 改 import 路徑**

把 `server/` 底下所有 `.go` 檔的 `"github.com/yongde2900/morrow/server/internal/auth"` 改成 `".../internal/domain/auth"`，`designer` 同理；改完跑 `gofmt -l server` 確認沒有需要重新排版的檔案（import 排序可能改變）。

- [ ] **Step 3: 確認沒有殘留**

Run: `grep -rn 'server/internal/auth\|server/internal/designer' --include='*.go' server`
Expected: 沒有輸出。

- [ ] **Step 4: 建置與測試**

Run: `make db-up && cd server && go build ./... && go vet ./... && go test ./...`
Expected: 全部通過，測試數量和搬移前相同。

- [ ] **Step 5: 更新文件**

- `CLAUDE.md`「後端分層」：
  - 「領域 package」一項寫明位置 `server/internal/domain/<領域>/`。
  - 「跨領域流程 package」一項寫明位置 `server/internal/flow/<流程>/`，並把最後一句改成：「新的跨領域流程依主題在 `flow/` 底下另建 package；`flow/` 和 `domain/`、`platform/` 一樣只是分組的目錄，不在裡面直接放程式碼，也不建立 `usecase` 這類收納所有流程的 package。」
  - 「`platform/`」一項不變。
  - 在「領域依賴方向」之後加入 spec「`CLAUDE.md` 的 import 規則」的兩張表、「`flow` 之間不互相 import」那一句，以及 `worker` 的角色和 River 工作參數、`Worker` 實作的分工。
- `docs/tech-stack.md` 第 2 節：`<領域>/` 改成 `domain/<領域>/`，`<跨領域流程>/` 改成 `flow/<流程>/`。

- [ ] **Step 6: Commit**

```bash
git add -A server CLAUDE.md docs/tech-stack.md
git commit -m "Move domain packages under internal/domain"
```
