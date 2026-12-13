# App 的 lint 可以執行並納入 CI

> 日期：2026-12-13
> 狀態：設計確定

## 為什麼

`apps/mobile/AGENTS.md` 要求每個任務完成前跑 lint，但現在跑不起來：

- `pnpm --filter mobile lint`（`expo lint`）第一次執行時才會產生 `eslint.config.js`，專案沒有 commit 這個檔案。
- 產生設定之後，main 上有 24 個 error、56 個 warning，所以 lint 沒辦法當作檢查。
- CI 沒有跑 lint。

設計師頁那一輪（PR #15）的審查也提到 `jest --detectOpenHandles` 不會結束。在 main 和 PR #15 的分支上實測，一般跑和 `--runInBand` 跑都會在 40 秒內結束；這個參數會讓測試變慢，偶爾有一個測試超過 5 秒逾時，屬於使用者決定不處理的偶發逾時。所以 Jest 不在這個 PR 的範圍。

## 現況

| 規則 | 數量 | 位置 | 原因 |
|---|---|---|---|
| `import/export`（error） | 24 | `src/api/gen/endpoints/index.ts` | orval 產生的程式碼重複匯出 |
| `@typescript-eslint/no-redeclare`（warning） | 2 | `src/api/gen/models/` | orval 產生的 enum 寫法 |
| `import/first`（warning） | 40 | 測試檔 | `jest.mock(...)` 寫在 import 前面 |
| `@typescript-eslint/no-require-imports`（warning） | 14 | 測試檔 | `jest.mock` 的 factory 裡用 `require` |

## 做法

1. commit `apps/mobile/eslint.config.js`，沿用 `eslint-config-expo/flat`，並且忽略：
   - `dist/*`
   - `src/api/gen/**`：由 orval 產生，和 `server/internal/api/gen/` 一樣不手動修改，改了也會在下次 `make gen` 被蓋掉。
2. 測試檔：
   - `import/first`：把 import 移到檔案最上面。babel-jest 會把 `jest.mock` 提升到 import 之前執行，所以行為不變。
   - `no-require-imports`：`jest.mock` 的 factory 不能參考外面的 import，factory 裡用 `require` 是 Jest 的標準寫法。所以只對測試檔（`**/*.test.ts(x)`、`jest.setup.js`）關掉這條規則，正式程式碼照樣檢查。
3. `lint` script 改成 `expo lint --max-warnings 0`，warning 也算失敗，避免 warning 慢慢累積。
4. CI 的 App job 在 typecheck 之後加一步 `pnpm --filter mobile lint`。
5. `CLAUDE.md`「完成前」加上：改到 App 時，也要跑 `pnpm --filter mobile lint`。

## 和 PR #15 的順序

PR #15 先合併，這個 PR 之後再 rebase 到 main，讓 PR #15 新增的檔案也通過 lint。如果反過來，先合併這個 PR，CI 開始檢查 lint，PR #15 的 CI 就會失敗。

## 不做

- 不加新的 lint 規則或 Prettier，只讓現有的 Expo 設定可以執行。
- 不改 orval 的設定。
