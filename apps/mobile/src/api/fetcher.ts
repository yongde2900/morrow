import type { ProblemCode } from './gen/models';

// orval 產生的 hooks 都透過這個函式呼叫 API。非 2xx 回應會丟出 ApiError，讓 TanStack Query 進入錯誤狀態。
const baseURL = process.env.EXPO_PUBLIC_API_URL ?? 'http://localhost:8080';

// ErrorCode 是 ApiError 的 code：後端的 ProblemCode，加上 fetcher 和 hooks 自己產生的兩種。
// 後端新增、App 還不認得的錯誤碼在執行時仍是字串，畫面會顯示預設訊息。
export type ErrorCode = ProblemCode | 'UNKNOWN' | 'UNEXPECTED_RESPONSE';

// ApiError 帶著後端 Problem 的 code；畫面依 code 顯示訊息，message（後端 title）只用於除錯。
export class ApiError extends Error {
  constructor(
    readonly status: number,
    readonly code: ErrorCode,
    message: string,
    // problem 是解析後的回應本文，給需要額外欄位的畫面用。
    readonly problem?: Record<string, unknown>,
  ) {
    super(message);
    this.name = 'ApiError';
  }
}

// ServiceUnavailableError 代表連不上、逾時或被 proxy 擋下，和後端回應的 ApiError 分開。
export class ServiceUnavailableError extends Error {
  constructor() {
    super('service unavailable');
    this.name = 'ServiceUnavailableError';
  }
}

const timeoutMs = 10_000;
const unavailableStatuses = [502, 503, 504];

type FetcherHooks = {
  getToken: () => string | null;
  onUnauthorized: () => void;
  onServiceUnavailable: () => void;
};

let hooks: FetcherHooks = { getToken: () => null, onUnauthorized: () => {}, onServiceUnavailable: () => {} };

// configureFetcher 由各 feature 呼叫，只覆蓋傳入的欄位：auth 提供 token 和 session 失效時的處理方式，
// service 提供服務無法使用時的處理方式。
export const configureFetcher = (next: Partial<FetcherHooks>) => {
  hooks = { ...hooks, ...next };
};

const unavailable = () => {
  hooks.onServiceUnavailable();
  return new ServiceUnavailableError();
};

// send 送出請求並讀完本文，超過 timeoutMs 就放棄。呼叫端自己取消時，原樣丟出 AbortError。
const send = async (url: string, init: RequestInit) => {
  const caller = init.signal;
  const controller = new AbortController();
  const abort = () => controller.abort();
  let timedOut = false;
  const timer = setTimeout(() => {
    timedOut = true;
    abort();
  }, timeoutMs);
  if (caller?.aborted) {
    abort();
  }
  caller?.addEventListener('abort', abort);

  try {
    const res = await fetch(url, { ...init, signal: controller.signal });
    if (unavailableStatuses.includes(res.status)) {
      throw unavailable();
    }
    const body =
      res.status === 204
        ? undefined
        : await res.json().catch((error: unknown) => {
            // 讀本文時被取消或逾時要往外丟；其他情況是本文不是 JSON。
            if (controller.signal.aborted) {
              throw error;
            }
            return undefined;
          });
    return { res, body };
  } catch (error) {
    if (error instanceof ServiceUnavailableError || (caller?.aborted && !timedOut)) {
      throw error;
    }
    throw unavailable();
  } finally {
    clearTimeout(timer);
    caller?.removeEventListener('abort', abort);
  }
};

export const fetcher = async <T>(url: string, init?: RequestInit): Promise<T> => {
  const headers = new Headers(init?.headers);
  const token = hooks.getToken();
  if (token) {
    headers.set('Authorization', `Bearer ${token}`);
  }

  const { res, body } = await send(`${baseURL}${url}`, { ...init, headers });

  if (!res.ok) {
    const code: ErrorCode = typeof body?.code === 'string' ? (body.code as ErrorCode) : 'UNKNOWN';
    // 只有當這個請求用的 token 仍是目前的 token 時才登出；舊 token 晚到的 401 不能登出新的 session。
    if (code === 'UNAUTHENTICATED' && token && token === hooks.getToken()) {
      hooks.onUnauthorized();
    }
    const problem = typeof body === 'object' && body !== null ? body : undefined;
    throw new ApiError(res.status, code, typeof body?.title === 'string' ? body.title : res.statusText, problem);
  }
  return { data: body, status: res.status, headers: res.headers } as T;
};
