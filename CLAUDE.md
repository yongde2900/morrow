# Morrow

美業短影音平台的 monorepo。技術選型、API 規範、MVP 範圍：`docs/tech-stack.md`。

## 開發流程

每一輪只處理一個子功能，依序使用 superpowers skills：brainstorming → writing-plans → using-git-worktrees → subagent-driven-development（由 Herdr agent 執行）→ verification-before-completion → finishing-a-development-branch。

開始一輪、派任務給 Herdr agent、或準備合併之前，讀 `docs/superpowers/specs/2026-12-09-dev-workflow-and-backend-layering-design.md` 的 A 節。合併和刪除 worktree 一律等使用者 approve。

## 分層

在 `server/internal/` 或 `apps/mobile/src/` 新增、移動 package 或資料夾，或審查程式碼之前，讀同一份文件的 B 節（後端）和 C 節（App）。

## API 變更

先改 `api/openapi.yaml`，再執行 `make gen`，產生的程式碼一起 commit。`server/internal/api/gen/` 和 `apps/mobile/src/api/gen/` 由工具產生，要改就改規格後重新產生。

## 完成前

宣告完成之前，`make check-gen` 和 `make test` 都要實際執行並通過。Node 版本以 `.nvmrc` 為準。
