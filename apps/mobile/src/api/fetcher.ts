// orval 產生的 hooks 都透過這個函式呼叫 API。
const baseURL = process.env.EXPO_PUBLIC_API_URL ?? 'http://localhost:8080';

export const fetcher = async <T>(url: string, init?: RequestInit): Promise<T> => {
  const res = await fetch(`${baseURL}${url}`, init);
  const body = res.status === 204 ? undefined : await res.json();
  return { data: body, status: res.status, headers: res.headers } as T;
};
