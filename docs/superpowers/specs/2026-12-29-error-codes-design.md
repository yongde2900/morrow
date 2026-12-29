# 錯誤碼只有一個來源

> 日期：2026-12-29
> 狀態：設計確定

第一次定期審查（2026-12-29）架構審查的第 4 項。兩端都要改：先 server PR，再 App PR。

## 為什麼

- server：domain 用 `apperr.New` 定義錯誤碼，`handler` 另外用 `writeProblem` 直接寫 4 個（`BAD_REQUEST`、`INTERNAL`、`PAYLOAD_TOO_LARGE`、`INVALID_SIGNATURE`）。規格的 `Problem.code` 是 `string`，沒有列出可能的值。
- App：auth、designer、work 各有一份 `errors.ts` 對照表，另外約 6 處直接比對字串（`code === 'INVALID_CANCEL_TOKEN'`）。`ApiError.code` 是 `string`，server 改了錯誤碼，App 的 typecheck 和測試都抓不到。
- 三份對照表處理「不是 `ApiError` 的錯誤」的方式不一致：auth、designer 只有 `ServiceUnavailableError` 才顯示「連線中斷」，work 把所有非 `ApiError` 都當連線問題。

## 使用者的決定

- server 用「`apperr.New` 時登記」收集程式用到的錯誤碼，`handler` 的測試比對規格的 enum（2026-12-29）。
- App 的共用邏輯：不是 `ApiError` 的錯誤一律顯示「連線中斷，請再試一次」（2026-12-29）。

## 設計：server PR

### 規格

`api/openapi.yaml` 新增 schema `ProblemCode`：`type: string`、`enum` 列出 server 會回的全部錯誤碼（依字母排序），`description` 說明「新增或改名錯誤碼時先改這裡；server 的測試會比對程式用到的錯誤碼」。`Problem.code` 改成 `$ref: "#/components/schemas/ProblemCode"`，保留原本的 description 和 example（example 改成一個真的錯誤碼，例如 `EMAIL_TAKEN`）。

`make gen` 之後：

- Go：`gen.ProblemCode` 型別、每個值的常數、`Valid()`；`gen.Problem.Code` 變成 `gen.ProblemCode`。
- TS：`ProblemCode` union 型別和同名常數物件；`Problem.code` 變成 `ProblemCode`。App 現在用的是自己的 `ApiError.code: string`，所以這個 PR 不影響 App 的 typecheck。

`make breaking`（oasdiff）要通過；若回報 ERR，記下輸出再決定。

### apperr 登記

```go
var (
	mu    sync.Mutex
	codes = map[string]struct{}{}
)

// New 建立錯誤並登記 code；Codes 回傳登記過的全部 code，給比對規格的測試用。
func New(code string, status int, title string) *Error { …登記 code… }

// Codes 回傳 New 登記過的 code，依字母排序。
func Codes() []string
```

- 錯誤碼都定義成 package 層級的變數，import 這個 package 時就會登記。
- 同一個 code 可以有不同的 title（例如兩個 `INVALID_COVER_TIME`），登記只看 code。

### handler

`handler` 的 4 個直接寫的錯誤碼改成 `apperr.New` 定義的 package 變數（`errBadRequest`、`errInternal`、`errPayloadTooLarge`、`errInvalidSignature`），呼叫端改用它們；`writeProblem` 改成收 `*apperr.Error`（或新增收 `*apperr.Error` 的版本，原本收字串的刪掉）。`newProblem` 把 code 轉成 `gen.ProblemCode`。回應內容不變。

### 比對測試

`server/internal/handler/problem_codes_test.go`：

```go
// 在任何測試函式執行前取快照：測試裡用 apperr.New 建立的假錯誤碼（例如 "X"）不能混進來。
var registeredCodes = apperr.Codes()
```

- 每個 `registeredCodes` 都要 `gen.ProblemCode(code).Valid()`。
- 規格的 `ProblemCode` enum（`gen.GetSwagger()` 的 `components.schemas.ProblemCode.enum`）裡每個值都要在 `registeredCodes` 裡，避免規格留著沒人用的錯誤碼。
- 失敗訊息列出缺的錯誤碼。

`handler` import 全部的領域和 `flow`，所以它的測試看得到所有錯誤碼。

### 文件（server PR）

- `CLAUDE.md`「錯誤」一項補上：`code` 要列在 `api/openapi.yaml` 的 `ProblemCode` enum，`handler` 的測試會比對 `apperr.New` 登記的錯誤碼。
- `docs/tech-stack.md` 錯誤一節的範例 `BOOKING_SLOT_TAKEN` 補一句：可能的值列在規格的 `ProblemCode`。

## 設計：App PR

### 型別

`api/fetcher.ts`：

```ts
// ErrorCode 是 ApiError 的 code：後端的 ProblemCode，加上 fetcher 自己產生的兩種。
export type ErrorCode = ProblemCode | 'UNKNOWN' | 'UNEXPECTED_RESPONSE';
```

`ApiError.code` 改成 `ErrorCode`。fetcher 從回應讀到的字串照樣放進去（後端新增、App 還不認得的錯誤碼在執行時仍是字串，走預設訊息）。`'UNEXPECTED_RESPONSE'` 是 `useManageWorks` 自己丟的。

### 共用的錯誤訊息

新增 `api/errors.ts`：

```ts
// errorMessage 依後端的 code 回傳中文訊息，不使用後端的 title。不是 ApiError 的都當成連線問題。
export const errorMessage = (error: unknown, messages: Partial<Record<ErrorCode, string>>): string => {
  if (!(error instanceof ApiError)) {
    return '連線中斷，請再試一次';
  }
  return messages[error.code] ?? '發生錯誤，請稍後再試';
};
```

- `features/{auth,designer,work}/errors.ts` 只留各自的訊息表（型別 `Partial<Record<ErrorCode, string>>`），`authErrorMessage`、`designerErrorMessage`、`workErrorMessage` 改成呼叫 `errorMessage`。work 的 `INVALID_TAG`（訊息帶 `problem.detail`）留在 `workErrorMessage` 裡，先處理它再交給 `errorMessage`。
- `useManageWorks` 的錯誤訊息函式也改用 `errorMessage`。
- `ServiceSheet`、`ContactForm` 的 `errorFields` 型別改成 `Partial<Record<ErrorCode, …>>`。
- `PendingDeletionNotice` 的 `(cause as { code?: string }).code` 改成 `cause instanceof ApiError && cause.code === …`。
- 其他直接比對 `code` 的地方不用改寫：`ApiError.code` 有型別之後，比對不存在的錯誤碼會在 typecheck 失敗。

行為改變：auth、designer 遇到「不是 `ApiError`、也不是 `ServiceUnavailableError`」的錯誤，訊息從「發生錯誤，請稍後再試」變成「連線中斷，請再試一次」（使用者決定）。

### 文件（App PR）

`CLAUDE.md`「App 分層」的 `api/` 一項補上 `errors.ts`（依錯誤碼回傳訊息的共用函式；各 feature 只放自己的訊息表）。

## 測試

**server**

- `apperr`：`Codes()` 包含 `New` 建立過的 code、依字母排序、重複的 code 只出現一次。
- `handler/problem_codes_test.go`：上面的兩個方向。改壞的確認：在某個領域加一個沒列進規格的錯誤碼，測試要失敗。
- 既有的 handler 測試（Problem 回應內容）繼續通過。

**App**

- `api/errors.test.ts`：`ApiError` 有對應訊息、沒有對應訊息、`ServiceUnavailableError`、一般 `Error`（都回連線中斷）。
- 既有的 `features/*/errors.test.ts` 跟著行為改變調整：auth 的「一般錯誤」案例改成期待「連線中斷，請再試一次」。
- typecheck：在測試以外暫時寫 `error.code === 'NOT_A_CODE'` 應該編譯失敗（審查時用 mutation 確認，不留在程式裡）。

## 驗證

- server PR：`make db-up` 之後 `make check-gen`、`make breaking`、`make test` 通過。
- App PR：再加上 `pnpm --filter mobile lint`。

## 不做

- 把 domain 的 `Error.Code` 型別改成 `gen.ProblemCode`：domain 不能 import `api/gen`。
- App 依錯誤碼的 HTTP status 做處理（`isNotFound` 看 `status === 404`）：不在這次範圍。
