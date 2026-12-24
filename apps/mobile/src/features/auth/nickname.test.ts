import { nicknameError, validateNickname } from './nickname';

describe('validateNickname', () => {
  it.each(['小美', ' Amy ', '暱'.repeat(30), '😀'.repeat(30)])('accepts %p', (value) => {
    expect(validateNickname(value)).toBeUndefined();
  });

  it.each(['', '   ', '暱'.repeat(31)])('rejects %p', (value) => {
    expect(validateNickname(value)).toBe(nicknameError);
  });
});
