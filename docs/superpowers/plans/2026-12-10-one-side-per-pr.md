# 一個 PR 只改一端 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 把「一個 PR 只能改 server 端或 App 端其中一邊」寫進開發流程規則。

**Architecture:** 只改文件。規則完整寫在根目錄 `CLAUDE.md` 的「開發流程」，作為唯一來源，不引用流程設計文件；流程設計文件的 A 節只加一行修訂註記，說明這條規則在 `CLAUDE.md`。

**Tech Stack:** Markdown

**Spec:** `docs/superpowers/specs/2026-12-10-one-side-per-pr-design.md`

## Global Constraints

- 文件用繁體中文，語氣和用詞沿用 `CLAUDE.md` 現有的寫法：條列、短句、規則直接陳述。
- `CLAUDE.md` 裡這條規則不寫「見 A 節」或其他指向流程設計文件的引用；讀者只看 `CLAUDE.md` 就能照做。
- 不改 `CLAUDE.md` 的分層、資料庫等其他段落，也不改流程設計文件 A 節的既有內容和 B、C 節。
- commit 訊息只寫變更內容，不加 `Co-Authored-By` 或其他署名行。

## Review Focus

- `apps/mobile/src/api/gen/` 的歸屬最容易被誤判成 App 端：要明說它跟著改規格的 server PR，並寫出原因（`check-gen` 要求兩邊都和規格一致）。
- 根目錄共用檔案（`Makefile`、`.github/workflows/`、`.env.example`、`package.json`、`pnpm-lock.yaml`）兩端都可能要改：要寫明各自在自己的 PR 改自己那部分。
- 子功能兩端都要改時的順序：要寫明 server PR 合併之後才開始 App 部分，不能兩端同時開發。
- 只需要一端的子功能不受影響：要寫明照原本的流程做一個 PR。
- App 分支命名 `feat/<主題>-app` 要寫出來，避免和 server 分支 `feat/<主題>` 撞名。

---

### Task 1: 更新流程規則

**Files:**
- Modify: `CLAUDE.md`（「開發流程」一節）
- Modify: `docs/superpowers/specs/2026-12-09-dev-workflow-and-backend-layering-design.md`（A.2 末尾）

**Interfaces:**
- Consumes: 設計文件「規則」一節的內容（端的劃分表、兩端子功能的三個步驟）
- Produces: 無（之後的每一輪都依這份規則開 PR）

- [ ] **Step 1: 在 `CLAUDE.md` 的「開發流程」寫入完整規則**

在「開發流程」現有兩段之後，加一個小標「一個 PR 只改一端」，寫入：
1. 一個 PR 只能改 server 端或 App 端其中一邊。
2. 設計文件「哪些檔案屬於哪一端」的表格，和表格下方三點說明（產生的程式碼的歸屬和原因、文件跟著所屬端、根目錄設定跟著它服務的那一端）。
3. 設計文件「一個子功能同時需要兩端」的三個步驟，以及「只需要一端的子功能照原本的流程做一個 PR」。

內容照設計文件，不增減規則。

- [ ] **Step 2: 在 A 節加修訂註記**

在流程設計文件 A.2 末尾既有的「（2026-12-09 修訂：……）」之後，加一行：「（2026-12-10 修訂：一個 PR 只能改 server 端或 App 端其中一邊，規則寫在根目錄 `CLAUDE.md` 的「開發流程」。）」

- [ ] **Step 3: 檢查內容**

Run: `grep -nE '一端|feat/<主題>-app|check-gen|A 節' CLAUDE.md`
Expected: 有「一端」、`feat/<主題>-app`、`check-gen`；「A 節」只出現在原本第二段「讀 … A 節」那一行，新加的規則裡沒有。

Run: `git diff --stat`
Expected: 只改了 `CLAUDE.md` 和流程設計文件；流程設計文件只多一行修訂註記。

- [ ] **Step 4: Commit**

```bash
git add CLAUDE.md docs/superpowers/specs/2026-12-09-dev-workflow-and-backend-layering-design.md
git commit -m "Limit each PR to either server or app changes"
```
