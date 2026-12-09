# 開發流程與分層設定 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

> **注意：** 本計畫要求的 `Co-Authored-By` commit 署名已作廢，現行規則見根目錄 `CLAUDE.md` 的「Commit」一節。

**Goal:** 依 `docs/superpowers/specs/2026-12-09-dev-workflow-and-backend-layering-design.md` 的 D 節，讓 repo 的既有內容符合新的開發流程與分層規則。

**Architecture:** 三個任務：(1) 專案規則文件（`.gitignore`、根目錄 `CLAUDE.md`、`docs/tech-stack.md` 第 2 節）；(2) 移除 Expo 範本的示範程式碼，換成符合 C.1 結構的最小 App；(3) 建立 GitHub repo 並推上 main。後端 `server/internal/` 目前只有 `api/gen/` 和 `handler/`，已符合 B.1，不需要改。

**Tech Stack:** Expo SDK 58、expo-router、TanStack Query、TypeScript、Go、GitHub CLI

## Global Constraints

- 文件一律用繁體中文。
- 頁面放在 `apps/mobile/src/app/`；不預先建立空的 feature 或領域資料夾（spec B.1、C.1）。
- 產生的程式碼（`server/internal/api/gen/`、`apps/mobile/src/api/gen/`）不手改。
- Node 版本以 `.nvmrc`（24）為準。
- pnpm 目前會擋發布不到 24 小時的套件；在台灣時間 2026-12-10 08:00 以前，執行 pnpm 指令需要加 `--config.minimum-release-age=0`，或設定環境變數 `npm_config_minimum_release_age=0`。這是使用者同意的暫時做法，不要寫進設定檔。
- Commit 訊息結尾加上：`Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`

---

### Task 1: 專案規則文件

**Files:**
- Modify: `.gitignore`
- Create: `CLAUDE.md`
- Modify: `docs/tech-stack.md`（第 2 節「Repo 結構」的程式碼區塊，約第 32–57 行）

**Interfaces:**
- Consumes: 無
- Produces: 根目錄 `CLAUDE.md`，之後所有 session 和 Herdr agent 都會讀到；`.worktrees/` 被 git 忽略，供 using-git-worktrees 使用。

- [ ] **Step 1: 確認 `.worktrees/` 目前沒有被忽略**

Run: `cd /Users/jamie/open/morrow && git check-ignore -v .worktrees/x; echo "exit=$?"`
Expected: 沒有輸出，`exit=1`

- [ ] **Step 2: `.gitignore` 加入 `.worktrees/`**

在 `.gitignore` 最後加上：

```gitignore

# git worktree（superpowers:using-git-worktrees）
.worktrees/
```

- [ ] **Step 3: 確認已被忽略**

Run: `cd /Users/jamie/open/morrow && git check-ignore -v .worktrees/x; echo "exit=$?"`
Expected: 輸出 `.gitignore:<行號>:.worktrees/	.worktrees/x`，`exit=0`

- [ ] **Step 4: 建立根目錄 `CLAUDE.md`**

完整內容：

```markdown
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
```

- [ ] **Step 5: 更新 `docs/tech-stack.md` 第 2 節**

把第 2 節「Repo 結構」的整個程式碼區塊換成：

````markdown
```
morrow/
├── api/
│   └── openapi.yaml          # 唯一的 API 合約，兩端程式碼都從這裡產生
├── apps/
│   ├── mobile/               # Expo App
│   │   ├── src/
│   │   │   ├── app/          # expo-router 頁面
│   │   │   ├── features/     # 依領域分的功能
│   │   │   ├── ui/           # 共用 UI 元件和設計 token
│   │   │   ├── api/gen/      # orval 產生，不要手改
│   │   │   └── lib/
│   │   └── app.json
│   └── web/                  # 管理後台（MVP）；之後：官網、設計師網頁後台
├── server/
│   ├── cmd/
│   │   ├── apisrv/           # REST API
│   │   ├── worker/           # River 背景工作
│   │   └── dbmigrate/
│   ├── internal/
│   │   ├── api/gen/          # oapi-codegen 產生，不要手改
│   │   ├── handler/          # 實作產生的 API 介面
│   │   ├── apperr/           # 共用錯誤型別
│   │   ├── <領域>/           # auth、designer、shop、work、social、moderation
│   │   ├── <跨領域流程>/     # account、enforcement
│   │   └── platform/         # db、redis、cloudflare、river
│   └── db/                   # migration
├── docs/
├── CLAUDE.md                 # agent 開發規則
├── package.json              # pnpm workspace root
├── pnpm-workspace.yaml
└── Makefile                  # make gen：重新產生兩端程式碼
```

分層規則見 `docs/superpowers/specs/2026-12-09-dev-workflow-and-backend-layering-design.md` 的 B 節（後端）和 C 節（App）。
````

- [ ] **Step 6: 確認文件內容**

Run: `cd /Users/jamie/open/morrow && grep -nE '├── (service|model)/|^│   │   ├── app/' docs/tech-stack.md; echo "old=$?"; grep -c 'features/' docs/tech-stack.md; test -f CLAUDE.md && echo CLAUDE_OK`
Expected: 第一個 grep 沒有輸出且 `old=1`；`features/` 的數量至少 1；印出 `CLAUDE_OK`

- [ ] **Step 7: Commit**

```bash
cd /Users/jamie/open/morrow
git add .gitignore CLAUDE.md docs/tech-stack.md
git commit -F - <<'EOF'
Add CLAUDE.md and align docs with layering design

Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>
EOF
```

---

### Task 2: 移除 Expo 範本的示範程式碼

**Files:**
- Delete: `apps/mobile/src/components/`（整個資料夾）
- Delete: `apps/mobile/src/hooks/`（整個資料夾）
- Delete: `apps/mobile/src/constants/`（整個資料夾）
- Delete: `apps/mobile/src/global.css`
- Delete: `apps/mobile/src/app/explore.tsx`
- Delete: `apps/mobile/scripts/reset-project.js`（`scripts/` 變空後一起刪除）
- Delete: `apps/mobile/assets/images/` 裡的示範圖：`expo-badge.png`、`expo-badge-white.png`、`expo-logo.png`、`logo-glow.png`、`react-logo.png`、`react-logo@2x.png`、`react-logo@3x.png`、`tutorial-web.png`、`tabIcons/`
- Modify: `apps/mobile/package.json`（移除 `reset-project` script）
- Rewrite: `apps/mobile/src/app/_layout.tsx`
- Rewrite: `apps/mobile/src/app/index.tsx`

保留：`assets/expo.icon`、`assets/images/icon.png`、`favicon.png`、`splash-icon.png`、`android-icon-*.png`（`app.json` 有引用）。

**Interfaces:**
- Consumes: 無
- Produces: `src/app/_layout.tsx` 提供全 App 共用的 `QueryClientProvider`，之後 feature 使用 orval 產生的 hooks 時不需要再包 provider。

- [ ] **Step 1: 確認示範程式碼的引用現況**

Run: `cd /Users/jamie/open/morrow/apps/mobile && grep -rlE "@/components|@/hooks|@/constants|global\.css" src | sort`
Expected: 列出 `src/app/_layout.tsx`、`src/app/explore.tsx`、`src/app/index.tsx`，以及 `src/components/`、`src/constants/` 底下的檔案

- [ ] **Step 2: 刪除示範檔案**

```bash
cd /Users/jamie/open/morrow/apps/mobile
git rm -rq src/components src/hooks src/constants src/global.css src/app/explore.tsx scripts/reset-project.js
git rm -rq assets/images/expo-badge.png assets/images/expo-badge-white.png assets/images/expo-logo.png \
  assets/images/logo-glow.png assets/images/react-logo.png assets/images/react-logo@2x.png \
  assets/images/react-logo@3x.png assets/images/tutorial-web.png assets/images/tabIcons
npm pkg delete scripts.reset-project
```

- [ ] **Step 3: 重寫 `src/app/_layout.tsx`**

完整內容：

```tsx
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { Stack } from 'expo-router';

const queryClient = new QueryClient();

export default function RootLayout() {
  return (
    <QueryClientProvider client={queryClient}>
      <Stack screenOptions={{ headerShown: false }} />
    </QueryClientProvider>
  );
}
```

- [ ] **Step 4: 重寫 `src/app/index.tsx`**

完整內容（暫時的首頁，等 2.2 短影音流再替換）：

```tsx
import { StyleSheet, Text, View } from 'react-native';

export default function HomeScreen() {
  return (
    <View style={styles.container}>
      <Text style={styles.title}>Morrow</Text>
    </View>
  );
}

const styles = StyleSheet.create({
  container: {
    flex: 1,
    alignItems: 'center',
    justifyContent: 'center',
    backgroundColor: '#FFF7F8',
  },
  title: {
    fontSize: 32,
    color: '#2B1B24',
  },
});
```

- [ ] **Step 5: 確認沒有殘留引用**

Run: `cd /Users/jamie/open/morrow/apps/mobile && grep -rnE "@/components|@/hooks|@/constants|global\.css|reset-project|expo-badge|react-logo|tabIcons" src package.json app.json; echo "exit=$?"`
Expected: 沒有輸出，`exit=1`

- [ ] **Step 6: 型別檢查**

Run: `cd /Users/jamie/open/morrow/apps/mobile && ../../node_modules/.bin/tsc --noEmit; echo "tsc exit=$?"`
Expected: `tsc exit=0`

- [ ] **Step 7: 確認 iOS bundle 能打包**

Run: `cd /Users/jamie/open/morrow/apps/mobile && npx expo export --platform ios --output-dir /private/tmp/claude-501/-Users-jamie-open-morrow/96e5643c-1eac-47fe-9f9e-09a7e99371d7/scratchpad/expo-export 2>&1 | tail -5; echo "export exit=${pipestatus[1]}"`
Expected: 最後幾行顯示匯出完成，`export exit=0`

- [ ] **Step 8: 確認整個 repo 的測試仍通過**

Run: `cd /Users/jamie/open/morrow && make test 2>&1 | grep -E '^(ok|FAIL|---)|error' ; echo "test exit=${pipestatus[1]}"`
Expected: 出現 `ok  	github.com/yongde2900/morrow/server/internal/handler`，沒有 `FAIL` 或 `error TS`，`test exit=0`

- [ ] **Step 9: Commit**

```bash
cd /Users/jamie/open/morrow
git add -A apps/mobile
git commit -F - <<'EOF'
Remove Expo template demo code from mobile app

Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>
EOF
```

---

### Task 3: 建立 GitHub repo 並推上 main

這個任務會對外發布程式碼，**由協調者執行，不交給 implementer**，而且必須先取得使用者的決定。

**Files:** 無

**Interfaces:**
- Consumes: Task 1、Task 2 的 commit
- Produces: `origin` 指向 `github.com/yongde2900/morrow`，main 已推上去，之後每一輪可以開 PR 跑 CI。

- [ ] **Step 1: 詢問使用者 repo 要公開還是私人**

在使用者回答之前不要執行後面的步驟。

- [ ] **Step 2: 確認目前的 GitHub 身分**

Run: `cd /Users/jamie/open/morrow && ssh -T git@github.com-yongde 2>&1 | head -1; gh auth status 2>&1 | grep -E 'Logged in|account'`
Expected: SSH 顯示 `Hi yongde2900!`。如果 `gh` 目前登入的不是 yongde2900，停下來請使用者執行 `! gh auth login`（或 `! gh auth switch --user yongde2900`），不要用其他帳號建 repo。

- [ ] **Step 3: 建立 repo 並推送**

依 Step 1 的回答把 `<visibility>` 換成 `--private` 或 `--public`：

```bash
cd /Users/jamie/open/morrow
gh repo create yongde2900/morrow <visibility> --source . --remote origin
git push -u origin main
```

- [ ] **Step 4: 確認推送結果和 CI**

Run: `cd /Users/jamie/open/morrow && git remote get-url origin && git status -sb | head -1 && gh run list --limit 1`
Expected: remote 是 `git@github.com:yongde2900/morrow.git`（會被 `~/.gitconfig-yongde` 改寫成 yongde 的 key）；分支狀態顯示 `## main...origin/main`；列出一次 CI 執行。台灣時間 2026-12-10 08:00 以前，CI 的 pnpm install 會因為套件發布未滿 24 小時而失敗，這是預期的結果，要如實回報給使用者。
