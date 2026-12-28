export const nicknameError = '暱稱需要 1 到 30 個字';

// validateNickname 只檢查長度：去掉前後空白後 1 到 30 個字（以 code point 計）。
// 其他規則（零寬字元、控制字元）以 server 回的 INVALID_NICKNAME 為準。
export const validateNickname = (raw: string): string | undefined => {
  const length = Array.from(raw.trim()).length;
  return length >= 1 && length <= 30 ? undefined : nicknameError;
};
