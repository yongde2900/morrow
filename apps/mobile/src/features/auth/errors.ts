import { ApiError, ServiceUnavailableError } from '@/api/fetcher';

const messages: Record<string, string> = {
  INVALID_EMAIL: 'Email 格式不正確',
  WEAK_PASSWORD: '密碼需要 8 到 128 個字元',
  EMAIL_TAKEN: '這個 Email 已經註冊過了',
  INVALID_CREDENTIALS: 'Email 或密碼不正確',
  TOO_MANY_ATTEMPTS: '登入失敗太多次，請 15 分鐘後再試',
  INVALID_PASSWORD: '密碼不正確',
  INVALID_CANCEL_TOKEN: '請重新登入',
  INVALID_NICKNAME: '暱稱需要 1 到 30 個字',
};

// authErrorMessage 依後端的 code 回傳中文訊息，不使用後端的 title。
export const authErrorMessage = (error: unknown): string => {
  if (error instanceof ServiceUnavailableError) {
    return '連線中斷，請再試一次';
  }
  if (error instanceof ApiError) {
    return messages[error.code] ?? '發生錯誤，請稍後再試';
  }
  return '發生錯誤，請稍後再試';
};
