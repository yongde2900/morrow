# 後端 package 分組 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 把領域 package 搬到 `server/internal/domain/`，預留 `server/internal/flow/`，並用 depguard 在 CI 檢查分層規則。

**Architecture:** 只改目錄和 import 路徑，package 名稱與程式行為不變。depguard 規則放在 `server/.golangci.yml`，以 `go run` 固定版本執行，由 `make lint` 和 CI 的後端 job 呼叫。

**Tech Stack:** Go 1.27、golangci-lint v2.16.0（depguard）、GNU Make、GitHub Actions。

**Spec:** `docs/superpowers/specs/2026-12-11-server-package-layout-design.md`

## Global Constraints

- module 路徑：`github.com/yongde2900/morrow/server`；下文的路徑都省略前綴 `github.com/yongde2900/morrow/server/internal/`。
- 搬移用 `git mv`，保留檔案歷史。
- package 名稱不變（`auth`、`designer`）；除了 import 路徑，不改任何程式碼。
- golangci-lint 只啟用 depguard（`linters.default: none`），版本固定 `v2.16.0`，以 `go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.16.0` 執行。
- depguard 的 `pkg` 是前綴比對；規則表見 spec「depguard 規則」，一字不差照抄。
- commit 訊息只寫變更內容，不加署名行。
- 完成前：`make db-up`、`make check-gen`、`make test`、`make lint` 都要通過。

## Review Focus

- 搬移後還有舊路徑殘留（程式、測試、`go:generate` 註解、文件）：`grep -rn 'internal/auth"\|internal/designer"'` 應該沒有結果。
- depguard 規則寫錯成不會觸發：每條規則都要實際放一個違規的 import 看到失敗（Task 2 Step 2），驗證後還原。
- 前綴比對：`domain/auth` 也會擋到名稱以 `auth` 開頭的其他 package（例如 `domain/authz`）。目前的領域名稱沒有互為前綴的情況；之後新增領域時要檢查。
- `make lint` 第一次執行要下載並編譯 golangci-lint，CI 的 Go cache 要能重用（沿用 `actions/setup-go` 的 cache）。
- `CLAUDE.md` 改寫「集合 package」那句之後，和 `domain/`、`flow/` 目錄不互相矛盾。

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
- `docs/tech-stack.md` 第 2 節：`<領域>/` 改成 `domain/<領域>/`，`<跨領域流程>/` 改成 `flow/<流程>/`。

- [ ] **Step 6: Commit**

```bash
git add -A server CLAUDE.md docs/tech-stack.md
git commit -m "Move domain packages under internal/domain"
```

### Task 2: depguard 檢查分層

**Files:**
- Create: `server/.golangci.yml`
- Modify: `Makefile`（新增 `lint`）、`.github/workflows/ci.yml`（後端 job 加一步）、`CLAUDE.md`（後端分層加一句、「完成前」加 `make lint`）

**Interfaces:**
- Consumes: Task 1 的路徑。
- Produces: `make lint`。

- [ ] **Step 1: 寫設定與 make 目標**

- `server/.golangci.yml`：`version: "2"`，`linters.default: none`、`enable: [depguard]`；`settings.depguard.rules` 依 spec 的表各寫一條規則，名稱用表的第一欄（英文 key：`domain`、`platform`、`flow`、`auth`、`designer`、`shop`、`work`、`social`、`moderation`），`files` 用 `**/internal/<路徑>/**`，`deny` 每項的 `desc` 用中文寫出原因（例如「領域不能 import 跨領域流程」）。
- `Makefile`：

```make
GOLANGCI_LINT := go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.16.0

## 用 depguard 檢查後端的分層規則
lint:
	cd server && $(GOLANGCI_LINT) run ./...
```

並把 `lint` 加進 `.PHONY`。

- [ ] **Step 2: 確認每條規則都會觸發**

Run: `make lint`
Expected: 通過（exit 0）。

接著對每條規則各做一次：在受規則限制的 package 裡暫時加一個被禁止的 import（例如在 `internal/domain/auth` 的任一檔案加 `_ "github.com/yongde2900/morrow/server/internal/domain/designer"`；`flow`、還不存在的領域就暫時建一個只含 `package <名稱>` 和該 import 的檔案），跑 `make lint`，確認失敗訊息出自那條規則的名稱，再還原。這一步的暫時檔案都不 commit；把每條規則的結果記進任務報告。

- [ ] **Step 3: CI**

`.github/workflows/ci.yml` 的 `server` job，在 `go vet ./...` 之後加：

```yaml
      - name: 分層檢查
        run: make lint
        working-directory: .
```

- [ ] **Step 4: 更新 `CLAUDE.md`**

- 「後端分層」開頭說明下加一句：「依賴方向由 `server/.golangci.yml` 的 depguard 規則檢查（`make lint`）；修改分層時，同時更新這裡和那份設定。」
- 「完成前」改成：先 `make db-up`，再實際執行 `make check-gen`、`make test`、`make lint` 並確認通過。

- [ ] **Step 5: 全部驗證**

Run: `make db-up && make check-gen && make test && make lint && git status --short`
Expected: 全部通過，`git status` 只有這個任務預期的檔案。

- [ ] **Step 6: Commit**

```bash
git add server/.golangci.yml Makefile .github/workflows/ci.yml CLAUDE.md
git commit -m "Check backend layering with depguard"
```
