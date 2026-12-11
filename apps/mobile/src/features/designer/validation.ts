import type { DesignerApplicationInput } from '@/api/gen/models';

export const fieldMessages = {
  displayName: '請填寫 1 到 30 個字的姓名或稱呼',
  shopName: '請填寫 1 到 50 個字的店名',
  instagram: 'Instagram 帳號只能有英文、數字、底線和句點，最多 30 個字',
  skills: '請至少選一個擅長項目',
};

export type FieldErrors = Partial<Record<keyof typeof fieldMessages, string>>;

// 和後端一樣以字元（rune）計長度，不是 UTF-16 code unit。
const lengthBetween = (value: string, max: number) => {
  const length = [...value.trim()].length;
  return length >= 1 && length <= max;
};

// validateApplication 在送出前做和後端相同的欄位檢查；正規化仍由後端做。
export const validateApplication = (input: DesignerApplicationInput): FieldErrors => {
  const errors: FieldErrors = {};
  if (!lengthBetween(input.displayName, 30)) {
    errors.displayName = fieldMessages.displayName;
  }
  if (!lengthBetween(input.shopName, 50)) {
    errors.shopName = fieldMessages.shopName;
  }
  if (!/^[a-z0-9._]{1,30}$/.test(input.instagram.trim().replace(/^@/, '').toLowerCase())) {
    errors.instagram = fieldMessages.instagram;
  }
  if (input.skills.length === 0) {
    errors.skills = fieldMessages.skills;
  }
  return errors;
};
