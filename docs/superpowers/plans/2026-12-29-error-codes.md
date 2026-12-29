# 錯誤碼只有一個來源 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 規格的 `Problem.code` 列成 `ProblemCode` enum，server 用測試確認程式用到的錯誤碼和 enum 一致；App 的 `ApiError.code` 用產生的型別，錯誤訊息的共用邏輯只寫一份。

**Architecture:** server：`apperr.New` 登記 code、`apperr.Codes()` 回傳；`handler` 的直接寫的錯誤碼改成 `apperr` 變數；`handler` 測試比對登記的 code 和 `gen.GetSwagger()` 的 enum。App：`ErrorCode = ProblemCode | 'UNKNOWN' | 'UNEXPECTED_RESPONSE'`，`api/errors.ts` 的 `errorMessage` 給各 feature 共用。

**Tech Stack:** Go、oapi-codegen、oasdiff、orval、TypeScript、jest。

設計：`docs/superpowers/specs/2026-12-29-error-codes-design.md`。

兩端各一個 PR：**server 部分**（Task 1、2）在 `feat/error-codes`；server PR 開出、CI 通過後，**App 部分**（Task 3）在從 server 分支開的 `feat/error-codes-app`。

## Global Constraints

- 一個 PR 只改一端：server 分支只改 `server/`、`api/openapi.yaml`、`make gen` 產生的兩邊程式碼、`CLAUDE.md` 的後端段落、`docs/tech-stack.md`、`docs/superpowers/`；App 分支只改 `apps/mobile/`（`src/api/gen/` 以外）和 `CLAUDE.md` 的 App 段落。
- 規格只做向下相容的變更；server PR 必須讓 App 繼續通過 typecheck。
- 先改 `api/openapi.yaml` 再 `make gen`，產生的程式碼一起 commit；不手改 `gen/`。
- 錯誤回應的內容（type、title、status、code、extensions）不變。
- App：不是 `ApiError` 的錯誤一律顯示「連線中斷，請再試一次」；`ApiError` 沒有對應訊息時顯示「發生錯誤，請稍後再試」（使用者決定，2026-12-29）。
- commit 訊息只寫變更內容，不加 `Co-Authored-By` 或其他署名行。
- 完成前 `make db-up`，再跑 `make check-gen`、`make breaking`、`make test`；App 再加 `pnpm --filter mobile lint`。

---

## server 部分

### Task 1: `apperr` 登記錯誤碼

**Files:**
- Modify: `server/internal/apperr/apperr.go`
- Test: `server/internal/apperr/apperr_test.go`

**Interfaces:**
- Produces: `func Codes() []string`（Task 2 使用）。

- [ ] **Step 1: 寫失敗的測試**

加到 `server/internal/apperr` 的測試檔（`package apperr_test`，`slices` 加進 import）：

```go
func TestCodesListsEveryCreatedCodeOnce(t *testing.T) {
	apperr.New("ZZ_CODES_TEST_B", 400, "b")
	apperr.New("ZZ_CODES_TEST_A", 400, "a")
	apperr.New("ZZ_CODES_TEST_A", 409, "a again")

	got := apperr.Codes()
	if !slices.IsSorted(got) {
		t.Fatalf("Codes() = %v, want sorted", got)
	}
	a, b := 0, 0
	for _, c := range got {
		switch c {
		case "ZZ_CODES_TEST_A":
			a++
		case "ZZ_CODES_TEST_B":
			b++
		}
	}
	if a != 1 || b != 1 {
		t.Fatalf("Codes() has ZZ_CODES_TEST_A %d times and ZZ_CODES_TEST_B %d times, want 1 each", a, b)
	}
}
```

- [ ] **Step 2: 跑測試確認失敗**

Run: `cd server && go test ./internal/apperr/ -count=1`
Expected: 編譯失敗，`undefined: apperr.Codes`。

- [ ] **Step 3: 實作**

`server/internal/apperr/apperr.go`（import 加 `slices`、`sync`）：

```go
var (
	mu    sync.Mutex
	codes = map[string]struct{}{}
)

// New 建立一個 Error 並登記它的 code。領域通常把它宣告成 package 層級的變數，再用 errors.Is 比對；
// 這樣 import 那個 package 時就會登記，比對規格的測試（handler）才看得到。
func New(code string, status int, title string) *Error {
	mu.Lock()
	codes[code] = struct{}{}
	mu.Unlock()
	return &Error{Code: code, Status: status, Title: title}
}

// Codes 回傳 New 登記過的 code，依字母排序，每個只出現一次。
func Codes() []string {
	mu.Lock()
	defer mu.Unlock()
	out := make([]string, 0, len(codes))
	for c := range codes {
		out = append(out, c)
	}
	slices.Sort(out)
	return out
}
```

（取代原本的 `New` 和它的註解。）

- [ ] **Step 4: 跑測試確認通過**

Run: `cd server && go test ./internal/apperr/ ./internal/importrules/ -count=1`
Expected: `ok`。

- [ ] **Step 5: Commit**

```bash
git add server/internal/apperr
git commit -m "Record every apperr code so a test can compare them with the spec"
```

---

### Task 2: 規格的 `ProblemCode` enum 和比對測試

**Files:**
- Modify: `api/openapi.yaml`（`components.schemas` 新增 `ProblemCode`；`Problem.code` 改成參照它）
- Regenerate: `server/internal/api/gen/`、`apps/mobile/src/api/gen/`（`make gen`）
- Modify: `server/internal/handler/problem.go`、`bodylimit.go`、`validate.go`、`webhook.go`
- Create: `server/internal/handler/problem_codes_test.go`
- Modify: `CLAUDE.md`（後端「錯誤」一項）、`docs/tech-stack.md`（錯誤一節）

**Interfaces:**
- Consumes: `apperr.Codes() []string`（Task 1）。
- Produces: 規格的 `ProblemCode`（App 部分使用產生的 TS `ProblemCode`）。

- [ ] **Step 1: 寫失敗的測試**

`server/internal/handler/problem_codes_test.go`：

```go
package handler

import (
	"slices"
	"testing"

	"github.com/yongde2900/morrow/server/internal/api/gen"
	"github.com/yongde2900/morrow/server/internal/apperr"
)

// 在任何測試函式執行前取快照：package 變數在 import 的 package 初始化之後、測試開始之前求值，
// 測試裡用 apperr.New 建立的假錯誤碼（例如 "X"）不會混進來。
var registeredCodes = apperr.Codes()

func TestEveryErrorCodeIsInTheSpec(t *testing.T) {
	for _, code := range registeredCodes {
		if !gen.ProblemCode(code).Valid() {
			t.Errorf("%s 沒有列在 api/openapi.yaml 的 ProblemCode", code)
		}
	}
}

func TestEverySpecErrorCodeIsUsed(t *testing.T) {
	spec, err := gen.GetSwagger()
	if err != nil {
		t.Fatal(err)
	}
	schema := spec.Components.Schemas["ProblemCode"]
	if schema == nil || schema.Value == nil || len(schema.Value.Enum) == 0 {
		t.Fatal("api/openapi.yaml 沒有 ProblemCode enum")
	}
	for _, v := range schema.Value.Enum {
		code, _ := v.(string)
		if !slices.Contains(registeredCodes, code) {
			t.Errorf("ProblemCode 的 %v 沒有任何程式用 apperr.New 建立", v)
		}
	}
}
```

- [ ] **Step 2: 跑測試確認失敗**

Run: `cd server && go test ./internal/handler/ -run 'ErrorCode' -count=1`
Expected: 編譯失敗，`undefined: gen.ProblemCode`。

- [ ] **Step 3: 改規格**

`api/openapi.yaml` 的 `components.schemas` 裡，`Problem` 前面新增：

```yaml
    ProblemCode:
      type: string
      description: |
        錯誤種類，App 依照它顯示對應的中文訊息。新增或改名錯誤碼時先改這裡；
        server 的測試（handler/problem_codes_test.go）會比對程式用 apperr.New 建立的錯誤碼。
      enum:
        - ACCOUNT_PENDING_DELETION
        - ALREADY_DESIGNER
        - APPLICATION_NOT_FOUND
        - APPLICATION_NOT_PENDING
        - APPLICATION_PENDING
        - BAD_REQUEST
        - DESIGNER_NOT_FOUND
        - EMAIL_TAKEN
        - INTERNAL
        - INVALID_BOOKING_URL
        - INVALID_CANCEL_TOKEN
        - INVALID_COVER_TIME
        - INVALID_CREDENTIALS
        - INVALID_CURSOR
        - INVALID_DESCRIPTION
        - INVALID_DISPLAY_NAME
        - INVALID_EMAIL
        - INVALID_FILTER
        - INVALID_HIDDEN_REASON
        - INVALID_INSTAGRAM
        - INVALID_LINE_ID
        - INVALID_NICKNAME
        - INVALID_PASSWORD
        - INVALID_PHONE
        - INVALID_REJECTION_REASON
        - INVALID_SERVICE_DURATION
        - INVALID_SERVICE_NAME
        - INVALID_SERVICE_ORDER
        - INVALID_SERVICE_PRICE
        - INVALID_SHOP_NAME
        - INVALID_SIGNATURE
        - INVALID_SKILLS
        - INVALID_TAG
        - INVALID_TAGS
        - NOT_DESIGNER
        - PAYLOAD_TOO_LARGE
        - SERVICE_NOT_FOUND
        - TOO_MANY_ATTEMPTS
        - TOO_MANY_SERVICES
        - UNAUTHENTICATED
        - VIDEO_TOO_LARGE
        - WEAK_PASSWORD
        - WORK_NOT_FOUND
        - WORK_STATUS_CONFLICT
```

`Problem.code` 改成：

```yaml
        code:
          $ref: "#/components/schemas/ProblemCode"
```

（原本 `code` 底下的 description「App 依照這個欄位顯示對應的中文訊息」移到 `ProblemCode` 的 description 了；example 若要保留，放在 `ProblemCode` 加 `example: EMAIL_TAKEN`。）

- [ ] **Step 4: 產生程式碼並檢查相容性**

Run: `make gen && make breaking`
Expected: `make gen` 產生 `gen.ProblemCode`（含常數和 `Valid()`）、TS 的 `apps/mobile/src/api/gen/models/problemCode.ts`。`make breaking` 沒有 ERR。若回報 ERR：停下來，把完整輸出寫進報告，狀態回 BLOCKED。

- [ ] **Step 5: 改 handler**

`server/internal/handler/problem.go`：

```go
// handler 自己產生的錯誤；用 apperr.New 定義，錯誤碼才會登記，比對規格的測試看得到。
var (
	errBadRequest       = apperr.New("BAD_REQUEST", http.StatusBadRequest, "請求格式不正確")
	errInternal         = apperr.New("INTERNAL", http.StatusInternalServerError, "伺服器發生錯誤")
	errPayloadTooLarge  = apperr.New("PAYLOAD_TOO_LARGE", http.StatusRequestEntityTooLarge, "請求內容太大")
	errInvalidSignature = apperr.New("INVALID_SIGNATURE", http.StatusUnauthorized, "簽章不正確")
)

func newProblem(e *apperr.Error) gen.Problem {
	return gen.Problem{Type: "about:blank", Title: e.Title, Status: e.Status, Code: gen.ProblemCode(e.Code)}
}

// writeProblem 寫出 RFC 9457 Problem。
func writeProblem(w http.ResponseWriter, e *apperr.Error) {
	writeProblemBody(w, e.Status, newProblem(e))
}
```

- `extendedProblem`：`p := newProblem(e)`。
- `requestErrorHandler`：`writeProblem(w, errBadRequest)`。
- `responseErrorHandler`：`writeProblem(w, appErr)`。
- `writeInternalError`：`writeProblem(w, errInternal)`。
- `bodylimit.go` 的 `writeTooLarge`：`writeProblem(w, errPayloadTooLarge)`。
- `validate.go`：`writeProblem(w, errBadRequest)`。
- `webhook.go`：`writeProblem(w, errInvalidSignature)`。

handler 既有測試若因 `gen.Problem.Code` 變成 `gen.ProblemCode` 而編譯失敗，只做型別轉換（例如 `string(p.Code)`），不改斷言的內容。

- [ ] **Step 6: 跑測試確認通過**

Run: `cd server && go test ./internal/handler/ ./internal/apperr/ ./internal/importrules/ -count=1`
Expected: `ok`。

改壞確認（做完還原）：在 `server/internal/domain/auth/model.go` 暫時加一行 `var errZZ = apperr.New("ZZ_NOT_IN_SPEC", 400, "x")`（`_ = errZZ` 避免未使用），跑 `go test ./internal/handler/ -run ErrorCode` 應該失敗並列出 `ZZ_NOT_IN_SPEC`；然後 `git checkout -- server/internal/domain/auth/model.go`。

- [ ] **Step 7: 更新文件**

`CLAUDE.md`「後端分層」的「錯誤」一項，在「領域回傳 `apperr.Error{Code, Status, Title}`；`handler` 轉成 RFC 9457 `application/problem+json`。」之後加：

```markdown
`Code` 要列在 `api/openapi.yaml` 的 `ProblemCode` enum：`apperr.New` 會登記錯誤碼，`handler` 的測試比對登記的錯誤碼和 enum，兩邊要一致（錯誤碼都用 `apperr.New` 定義成 package 變數，handler 自己的也一樣）。
```

`docs/tech-stack.md` 錯誤一節「App 依照 `code` 顯示對應的中文訊息，不直接顯示 `title`。」之後加一句：`code` 可能的值列在 `api/openapi.yaml` 的 `ProblemCode`。

- [ ] **Step 8: 確認產生的程式碼一致並 commit**

Run: `make check-gen && cd apps/mobile && pnpm typecheck`
Expected: 都通過（App 還用自己的 `ApiError.code: string`，不受影響）。

```bash
git add api/openapi.yaml server/internal/api/gen apps/mobile/src/api/gen server/internal/handler CLAUDE.md docs/tech-stack.md
git commit -m "List error codes as the ProblemCode enum and check them against apperr"
```

---

## App 部分

在 server PR 開出、CI 通過之後，從 `feat/error-codes` 開 worktree `.worktrees/error-codes-app`、分支 `feat/error-codes-app` 再做。

### Task 3: `ErrorCode` 型別和共用的 `errorMessage`

**Files:**
- Modify: `apps/mobile/src/api/fetcher.ts`
- Create: `apps/mobile/src/api/errors.ts`、`apps/mobile/src/api/errors.test.ts`
- Modify: `apps/mobile/src/features/{auth,designer,work}/errors.ts` 和各自的 `errors.test.ts`
- Modify: `apps/mobile/src/features/work/hooks/useManageWorks.ts`、`useManageWorks.test.tsx`
- Modify: `apps/mobile/src/features/designer/components/{ServiceSheet,ContactForm}.tsx`
- Modify: `apps/mobile/src/features/auth/components/PendingDeletionNotice.tsx`
- Modify: `CLAUDE.md`（App 分層的 `api/` 一項）

**Interfaces:**
- Consumes: `apps/mobile/src/api/gen/models/problemCode.ts` 的 `ProblemCode`（server 部分產生）。
- Produces: `export type ErrorCode`（`api/fetcher.ts`）、`export const errorMessage`（`api/errors.ts`）。

- [ ] **Step 1: 寫失敗的測試**

`apps/mobile/src/api/errors.test.ts`：

```ts
import { errorMessage } from './errors';
import { ApiError, ServiceUnavailableError } from './fetcher';

const messages = { EMAIL_TAKEN: '這個 Email 已經註冊過了' };

describe('errorMessage', () => {
  it('uses the message for the code instead of the backend title', () => {
    expect(errorMessage(new ApiError(409, 'EMAIL_TAKEN', 'backend title'), messages)).toBe('這個 Email 已經註冊過了');
  });

  it('falls back to a generic message for a code without a message', () => {
    expect(errorMessage(new ApiError(500, 'INTERNAL', 'stack trace here'), messages)).toBe('發生錯誤，請稍後再試');
  });

  it('treats anything that is not an ApiError as a connection problem', () => {
    expect(errorMessage(new ServiceUnavailableError(), messages)).toBe('連線中斷，請再試一次');
    expect(errorMessage(new TypeError('Network request failed'), messages)).toBe('連線中斷，請再試一次');
  });
});
```

auth、designer 的 `errors.test.ts`：`new TypeError('Network request failed')` 那一行的期待值改成 `'連線中斷，請再試一次'`。

`useManageWorks.test.tsx` 的 `workActionError` 測試：`new Error('boom')` 的期待值改成 `'連線中斷，請再試一次'`，並加一行 `expect(workActionError(new ApiError(500, 'INTERNAL', 'x'))).toBe('發生錯誤，請稍後再試');`。

- [ ] **Step 2: 跑測試確認失敗**

Run: `pnpm --filter mobile exec jest src/api/errors.test.ts src/features/auth/errors.test.ts src/features/designer/errors.test.ts src/features/work/hooks/useManageWorks.test.tsx`
Expected: FAIL（`./errors` 不存在；auth、designer、workActionError 的新期待值不符）。

- [ ] **Step 3: `ErrorCode` 型別**

`apps/mobile/src/api/fetcher.ts`：

```ts
import type { ProblemCode } from './gen/models';

// ErrorCode 是 ApiError 的 code：後端的 ProblemCode，加上 fetcher 和 hooks 自己產生的兩種。
// 後端新增、App 還不認得的錯誤碼在執行時仍是字串，畫面會顯示預設訊息。
export type ErrorCode = ProblemCode | 'UNKNOWN' | 'UNEXPECTED_RESPONSE';
```

`ApiError` 的 `readonly code: string` 改成 `readonly code: ErrorCode`。`fetcher` 裡 `const code = typeof body?.code === 'string' ? body.code : 'UNKNOWN';` 改成 `const code: ErrorCode = typeof body?.code === 'string' ? (body.code as ErrorCode) : 'UNKNOWN';`。

- [ ] **Step 4: 共用的 `errorMessage`**

`apps/mobile/src/api/errors.ts`：

```ts
import { ApiError, type ErrorCode } from './fetcher';

// errorMessage 依後端的 code 回傳中文訊息，不使用後端的 title。不是 ApiError 的都當成連線問題。
export const errorMessage = (error: unknown, messages: Partial<Record<ErrorCode, string>>): string => {
  if (!(error instanceof ApiError)) {
    return '連線中斷，請再試一次';
  }
  return messages[error.code] ?? '發生錯誤，請稍後再試';
};
```

- [ ] **Step 5: 各 feature 改用它**

`features/auth/errors.ts`：

```ts
import { errorMessage } from '@/api/errors';
import type { ErrorCode } from '@/api/fetcher';

const messages: Partial<Record<ErrorCode, string>> = {
  // …原本的訊息表不變…
};

export const authErrorMessage = (error: unknown): string => errorMessage(error, messages);
```

`features/designer/errors.ts` 同樣改法（訊息表不變，`designerErrorMessage = (error) => errorMessage(error, messages)`）。

`features/work/errors.ts`：

```ts
import { errorMessage } from '@/api/errors';
import { ApiError, type ErrorCode } from '@/api/fetcher';

export const tagsMessage = '請選 1 到 5 個風格標籤';

const messages: Partial<Record<ErrorCode, string>> = {
  // …原本的訊息表不變…
};

// workErrorMessage：INVALID_TAG 的訊息帶出是哪個標籤，其他交給 errorMessage。
export const workErrorMessage = (error: unknown): string => {
  if (error instanceof ApiError && error.code === 'INVALID_TAG') {
    const tag = error.problem?.detail;
    return typeof tag === 'string' ? `標籤「${tag}」不能用，標籤要 1 到 20 個字，不能有空白或 #` : '標籤格式不正確';
  }
  return errorMessage(error, messages);
};
```

`features/work/hooks/useManageWorks.ts` 的 `workActionError`：

```ts
const actionMessages: Partial<Record<ErrorCode, string>> = {
  WORK_STATUS_CONFLICT: '作品狀態已經改變，請重新整理',
  WORK_NOT_FOUND: '這支作品已經不存在',
};

export const workActionError = (error: unknown): string => errorMessage(error, actionMessages);
```

（import `errorMessage` 和 `type ErrorCode`。）

`ServiceSheet.tsx`、`ContactForm.tsx`：`errorFields` 的型別從 `Record<string, keyof FieldErrors>` 改成 `Partial<Record<ErrorCode, keyof FieldErrors>>`（import `type ErrorCode`）。

`PendingDeletionNotice.tsx`：`if ((cause as { code?: string }).code === 'INVALID_CANCEL_TOKEN')` 改成 `if (cause instanceof ApiError && cause.code === 'INVALID_CANCEL_TOKEN')`（import `ApiError`）。

`WorkActionSheet.test.tsx` 傳入的 `error: '操作失敗，請稍後再試'` 只是畫面要顯示的字串，不必改。

- [ ] **Step 6: 更新 `CLAUDE.md`**

「App 分層」的

```markdown
- **`api/`**：`gen/`（orval 產生）和 `fetcher.ts`。
```

換成

```markdown
- **`api/`**：`gen/`（orval 產生）、`fetcher.ts`（`ApiError.code` 的型別是產生的 `ProblemCode`，比對錯誤碼打錯時 typecheck 會失敗）和 `errors.ts`（`errorMessage`：依錯誤碼回傳訊息的共用函式；各 feature 只放自己的訊息表）。
```

- [ ] **Step 7: 跑測試確認通過**

Run: `pnpm --filter mobile exec jest && pnpm --filter mobile typecheck && pnpm --filter mobile lint`
Expected: 全部通過。

改壞確認（做完還原）：在 `PendingDeletionNotice.tsx` 把 `'INVALID_CANCEL_TOKEN'` 暫時改成 `'INVALID_CANCEL_TOKN'`，`pnpm --filter mobile typecheck` 應該失敗；然後 `git checkout -- apps/mobile/src/features/auth/components/PendingDeletionNotice.tsx`。

- [ ] **Step 8: Commit**

```bash
git add apps/mobile/src CLAUDE.md
git commit -m "Type ApiError codes with ProblemCode and share one errorMessage"
```

---

### 最終驗證（每個 PR 各做一次）

- [ ] `make db-up`
- [ ] `make check-gen`：結束碼 0。
- [ ] `make breaking`：結束碼 0（server PR）。
- [ ] `make test`：結束碼 0。
- [ ] `pnpm --filter mobile lint`：結束碼 0（App PR）。
