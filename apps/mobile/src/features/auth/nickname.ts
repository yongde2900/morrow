export const nicknameError = '暱稱需要 1 到 30 個字';

// validateNickname 和 server 的規則一致：去掉前後空白後 1 到 30 個字（以 code point 計）。
export const validateNickname = (raw: string): string | undefined => {
  const length = Array.from(raw.trim()).length;
  return length >= 1 && length <= 30 ? undefined : nicknameError;
};
