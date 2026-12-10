# 一個 PR 只改一端 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 把「一個 PR 只能改 server 端或 App 端其中一邊」寫進開發流程規則。

**Architecture:** 只改文件。詳細規則寫進流程設計文件的 A 節（A.1 加「哪些檔案屬於哪一端」，A.2 加「一個子功能同時需要兩端」的步驟）；根目錄 `CLAUDE.md` 的「開發流程」加一段摘要，指向 A 節。

**Tech Stack:** Markdown

**Spec:** `docs/superpowers/specs/2026-12-10-one-side-per-pr-design.md`

## Global Constraints

- 文件用繁體中文，語氣和用詞沿用兩份文件現有的寫法。
- 修訂 A 節時，比照 A.2 末尾既有的寫法加上修訂註記：「（2026-12-10 修訂：……）」。
- 不改 B、C 節，也不改 `CLAUDE.md` 的分層、資料庫等其他段落。
- commit 訊息只寫變更內容，不加 `Co-Authored-By` 或其他署名行。

## Review Focus

- 讀者只看 `CLAUDE.md` 時，也要知道規則存在，並知道細節在 A 節：摘要裡要有「一個 PR 只改一端」和「兩端都要改時，server PR 合併後才開始 App」。
- `apps/mobile/src/api/gen/` 的歸屬最容易被誤判成 App 端：A 節要明說它跟著改規格的 server PR，並寫出原因（`check-gen` 要求兩邊都和規格一致）。
- 根目錄共用檔案（`Makefile`、`.github/workflows/`、`.env.example`、`package.json`、`pnpm-lock.yaml`）兩端都可能要改：A 節要寫明各自在自己的 PR 改自己那部分。
- 只需要一端的子功能不受影響：A 節要寫明照原本的流程做一個 PR。
- App 分支命名：A 節要寫明 `feat/<主題>-app`，和 A.2 既有的 `feat/<主題>` 並列。

---

### Task 1: 更新流程規則

**Files:**
- Modify: `docs/superpowers/specs/2026-12-09-dev-workflow-and-backend-layering-design.md`（A.1、A.2）
- Modify: `CLAUDE.md`（「開發流程」一節）

**Interfaces:**
- Consumes: 設計文件「規則」一節的內容（端的劃分表、兩端子功能的三個步驟）
- Produces: 無（之後的每一輪都依這份規則開 PR）

- [ ] **Step 1: 在 A.1 加入「一個 PR 只改一端」**

在 A.1 現有段落之後加一段：一個 PR 只能改 server 端或 App 端其中一邊。接著放設計文件「哪些檔案屬於哪一端」的表格，和表格下方三點說明（產生的程式碼的歸屬和原因、文件跟著所屬端、根目錄設定跟著它服務的那一端），內容照設計文件，不增減規則。最後加修訂註記「（2026-12-10 修訂：新增一個 PR 只改一端的規則。）」。

- [ ] **Step 2: 在 A.2 加入兩端子功能的步驟**

在 A.2 步驟表格和既有修訂註記之後，加一個小標「一個子功能同時需要兩端」，寫設計文件的三個步驟：共用一份設計文件、計畫分 server 和 App 兩部分；先走完 server 部分到合併；合併後才從更新後的 main 開 `feat/<主題>-app` 做 App 部分，再走一次第 4 到 6 步。再加一句：只需要一端的子功能照上表做一個 PR。

- [ ] **Step 3: 在 `CLAUDE.md` 的「開發流程」加摘要**

在第一段之後加一段，內容是：一個 PR 只改 server 端或 App 端其中一邊；`api/openapi.yaml` 和兩邊產生的程式碼算 server 端；子功能兩端都要改時，共用一份 spec，先做 server 的 PR，合併後才開始 App 的 PR；細節見 A 節。

- [ ] **Step 4: 檢查內容**

Run: `grep -nE '一端|feat/<主題>-app|check-gen|2026-12-10 修訂' CLAUDE.md docs/superpowers/specs/2026-12-09-dev-workflow-and-backend-layering-design.md`
Expected: `CLAUDE.md` 和 A 節都有「一端」；A 節有 `feat/<主題>-app`、`check-gen` 和「2026-12-10 修訂」。

Run: `git diff --stat`
Expected: 只改了這兩個檔案；B、C 節沒有變更（`git diff` 中沒有 `## B.`、`## C.` 之後的行）。

- [ ] **Step 5: Commit**

```bash
git add CLAUDE.md docs/superpowers/specs/2026-12-09-dev-workflow-and-backend-layering-design.md
git commit -m "Limit each PR to either server or app changes"
```
