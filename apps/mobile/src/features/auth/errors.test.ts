import { ApiError, ServiceUnavailableError, type ErrorCode } from '@/api/fetcher';

import { authErrorMessage } from './errors';

describe('authErrorMessage', () => {
  it.each<[ErrorCode, string]>([
    ['INVALID_EMAIL', 'Email 格式不正確'],
    ['WEAK_PASSWORD', '密碼需要 8 到 128 個字元'],
    ['EMAIL_TAKEN', '這個 Email 已經註冊過了'],
    ['INVALID_CREDENTIALS', 'Email 或密碼不正確'],
    ['TOO_MANY_ATTEMPTS', '登入失敗太多次，請 15 分鐘後再試'],
    ['INVALID_PASSWORD', '密碼不正確'],
    ['INVALID_CANCEL_TOKEN', '請重新登入'],
  ])('maps %s', (code, message) => {
    expect(authErrorMessage(new ApiError(400, code, 'backend title'))).toBe(message);
  });

  it('maps INVALID_NICKNAME', () => {
    expect(authErrorMessage(new ApiError(422, 'INVALID_NICKNAME', 'backend title'))).toBe('暱稱需要 1 到 30 個字');
  });

  it('never shows the backend title for unknown codes', () => {
    expect(authErrorMessage(new ApiError(500, 'INTERNAL', 'stack trace here'))).toBe('發生錯誤，請稍後再試');
  });

  it('asks to try again later for other errors', () => {
    expect(authErrorMessage(new TypeError('Network request failed'))).toBe('連線中斷，請再試一次');
  });

  it('asks to retry when the service is unavailable', () => {
    expect(authErrorMessage(new ServiceUnavailableError())).toBe('連線中斷，請再試一次');
  });
});
