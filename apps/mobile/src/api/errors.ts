import { ApiError, type ErrorCode } from './fetcher';

// errorMessage 依後端的 code 回傳中文訊息，不使用後端的 title。不是 ApiError 的都當成連線問題。
export const errorMessage = (error: unknown, messages: Partial<Record<ErrorCode, string>>): string => {
  if (!(error instanceof ApiError)) {
    return '連線中斷，請再試一次';
  }
  return messages[error.code] ?? '發生錯誤，請稍後再試';
};
