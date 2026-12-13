# App lint 可以執行並納入 CI Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** `pnpm --filter mobile lint` 在乾淨的 checkout 上執行通過（0 error、0 warning），並在 CI 檢查。

**Architecture:** commit flat config（`eslint-config-expo/flat`），忽略產生的程式碼；測試檔整理 import 順序並對 `require` 放寬；CI 加一步。

**Tech Stack:** ESLint 9（flat config）、eslint-config-expo、Jest、GitHub Actions

**Spec:** `docs/superpowers/specs/2026-12-13-mobile-lint-design.md`

## Global Constraints

- 在 PR #15 合併、rebase 到 main 之後執行，PR #15 新增的檔案也要通過。
- 忽略 `dist/*`、`src/api/gen/**`；不改產生的程式碼和 orval 設定。
- `@typescript-eslint/no-require-imports` 只在 `**/*.test.ts`、`**/*.test.tsx`、`jest.setup.js` 關掉。
- `lint` script：`expo lint --max-warnings 0`。
- 不加新規則、不加 Prettier；不改測試行為。
- commit 訊息只寫變更內容，不加署名行。

## Review Focus

- 移動 import 之後，原本依賴 `jest.mock` 先執行的測試行為不變（整個 Jest 套件通過、測試數不變）。
- 正式程式碼（非測試檔）裡的 `require` 仍然會被擋。

---

### Task 1: lint 設定、測試檔整理、CI

**Files:**
- Create: `apps/mobile/eslint.config.js`
- Modify: `apps/mobile/package.json`（`lint` script）、有 warning 的測試檔、`.github/workflows/` 裡跑 App 檢查的 workflow、`CLAUDE.md`（「完成前」）

- [ ] **Step 1:** `pnpm --filter mobile lint` 確認目前失敗（記下 error/warning 數）。
- [ ] **Step 2:** 加 `eslint.config.js`（expo flat config + ignores + 測試檔的規則覆寫），`lint` 改成 `expo lint --max-warnings 0`。
- [ ] **Step 3:** 把測試檔的 import 移到最上面，修掉剩下的 warning。
- [ ] **Step 4:** 驗證：`pnpm --filter mobile lint` exit 0；`pnpm --filter mobile typecheck`；`pnpm --filter mobile test` 通過且測試數和修改前相同；在一個非測試檔暫時加 `require('x')` 確認 lint 會失敗，再移除。
- [ ] **Step 5:** CI 的 App job 在 typecheck 後加 `pnpm --filter mobile lint`；`CLAUDE.md`「完成前」加一句「改到 App 時，也要執行 `pnpm --filter mobile lint`」。
- [ ] **Step 6:** Commit：`Make the App lint runnable and check it in CI`
