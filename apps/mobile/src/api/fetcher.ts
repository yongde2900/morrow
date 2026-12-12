// orval 產生的 hooks 都透過這個函式呼叫 API。非 2xx 回應會丟出 ApiError，讓 TanStack Query 進入錯誤狀態。
const baseURL = process.env.EXPO_PUBLIC_API_URL ?? 'http://localhost:8080';

// ApiError 帶著後端 Problem 的 code；畫面依 code 顯示訊息，message（後端 title）只用於除錯。
export class ApiError extends Error {
  constructor(
    readonly status: number,
    readonly code: string,
    message: string,
    // problem 是解析後的回應本文，給需要額外欄位的畫面用。
    readonly problem?: Record<string, unknown>,
  ) {
    super(message);
    this.name = 'ApiError';
  }
}

type FetcherHooks = {
  getToken: () => string | null;
  onUnauthorized: () => void;
};

let hooks: FetcherHooks = { getToken: () => null, onUnauthorized: () => {} };

// configureFetcher 由 auth feature 呼叫，提供目前的 token 和 session 失效時的處理方式。
export const configureFetcher = (next: FetcherHooks) => {
  hooks = next;
};

export const fetcher = async <T>(url: string, init?: RequestInit): Promise<T> => {
  const headers = new Headers(init?.headers);
  const token = hooks.getToken();
  if (token) {
    headers.set('Authorization', `Bearer ${token}`);
  }

  const res = await fetch(`${baseURL}${url}`, { ...init, headers });
  const body = res.status === 204 ? undefined : await res.json().catch(() => undefined);

  if (!res.ok) {
    const code = typeof body?.code === 'string' ? body.code : 'UNKNOWN';
    // 只有當這個請求用的 token 仍是目前的 token 時才登出；舊 token 晚到的 401 不能登出新的 session。
    if (code === 'UNAUTHENTICATED' && token && token === hooks.getToken()) {
      hooks.onUnauthorized();
    }
    const problem = typeof body === 'object' && body !== null ? body : undefined;
    throw new ApiError(res.status, code, typeof body?.title === 'string' ? body.title : res.statusText, problem);
  }
  return { data: body, status: res.status, headers: res.headers } as T;
};
