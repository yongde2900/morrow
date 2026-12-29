import { errorMessage } from '@/api/errors';
import type { ErrorCode } from '@/api/fetcher';

const messages: Partial<Record<ErrorCode, string>> = {
  INVALID_EMAIL: 'Email 格式不正確',
  WEAK_PASSWORD: '密碼需要 8 到 128 個字元',
  EMAIL_TAKEN: '這個 Email 已經註冊過了',
  INVALID_CREDENTIALS: 'Email 或密碼不正確',
  TOO_MANY_ATTEMPTS: '登入失敗太多次，請 15 分鐘後再試',
  INVALID_PASSWORD: '密碼不正確',
  INVALID_CANCEL_TOKEN: '請重新登入',
  INVALID_NICKNAME: '暱稱需要 1 到 30 個字',
};

export const authErrorMessage = (error: unknown): string => errorMessage(error, messages);
