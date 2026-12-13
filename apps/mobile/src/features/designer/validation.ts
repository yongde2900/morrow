import type { DesignerApplicationInput, DesignerContact, DesignerServiceInput } from '@/api/gen/models';

export const fieldMessages = {
  displayName: '請填寫 1 到 30 個字的姓名或稱呼',
  shopName: '請填寫 1 到 50 個字的店名',
  instagram: 'Instagram 帳號只能有英文、數字、底線和句點，最多 30 個字',
  skills: '請至少選一個擅長項目',
  lineId: 'LINE ID 格式不正確',
  phone: '電話格式不正確',
  bookingUrl: '請輸入 https:// 開頭的網址',
  serviceName: '服務名稱需要 1 到 40 個字',
  serviceDuration: '時間需要 5 到 600 分鐘',
  servicePrice: '價格需要 0 到 1,000,000',
};

export const maxServices = 30;
export const tooManyServicesMessage = `最多 ${maxServices} 個服務項目`;

export type FieldErrors = Partial<Record<keyof typeof fieldMessages, string>>;

// 和後端一樣以字元（rune）計長度，不是 UTF-16 code unit。
const lengthBetween = (value: string, max: number) => {
  const length = [...value.trim()].length;
  return length >= 1 && length <= max;
};

const instagramValid = (value: string) => /^[a-z0-9._]{1,30}$/.test(value.trim().replace(/^@/, '').toLowerCase());

// validateApplication 在送出前做和後端相同的欄位檢查；正規化仍由後端做。
export const validateApplication = (input: DesignerApplicationInput): FieldErrors => {
  const errors: FieldErrors = {};
  if (!lengthBetween(input.displayName, 30)) {
    errors.displayName = fieldMessages.displayName;
  }
  if (!lengthBetween(input.shopName, 50)) {
    errors.shopName = fieldMessages.shopName;
  }
  if (!instagramValid(input.instagram)) {
    errors.instagram = fieldMessages.instagram;
  }
  if (input.skills.length === 0) {
    errors.skills = fieldMessages.skills;
  }
  return errors;
};

// 和後端的 textutil.Normalize 相同：移除零寬字元和頭尾空白。
const normalize = (value: string) => value.replace(/[\u200b-\u200d\u2060\ufeff]/g, '').trim();

// https:// 開頭、有主機名稱、不帶帳號密碼。
const bookingUrlPattern = /^https:\/\/(\[[^\]]+\]|[^/?#@:\s[\]]+)(:\d*)?([/?#].*)?$/;

const contactRules: Record<keyof DesignerContact, (value: string) => boolean> = {
  lineId: (value) => /^@?[a-z0-9._-]{4,20}$/.test(value.toLowerCase()),
  instagram: instagramValid,
  phone: (value) => /^\+?[0-9]{8,15}$/.test(value.replace(/[\s-]/g, '')),
  bookingUrl: (value) => bookingUrlPattern.test(value) && [...value].length <= 500,
};

// validateContact 檢查聯繫方式；欄位都選填，空的不檢查。
export const validateContact = (input: DesignerContact): FieldErrors => {
  const errors: FieldErrors = {};
  for (const field of Object.keys(contactRules) as (keyof DesignerContact)[]) {
    const value = normalize(input[field] ?? '');
    // \p{Cc}：控制字元，後端視為格式錯誤。
    if (value !== '' && (/\p{Cc}/u.test(value) || !contactRules[field](value))) {
      errors[field] = fieldMessages[field];
    }
  }
  return errors;
};

export type ServiceValues = { name: string; duration: string; price: string };

const integerBetween = (value: string, min: number, max: number) =>
  /^\d+$/.test(value) && Number(value) >= min && Number(value) <= max;

// validateService 檢查服務的輸入框內容；時間選填。
export const validateService = ({ name, duration, price }: ServiceValues): FieldErrors => {
  const errors: FieldErrors = {};
  const normalizedName = normalize(name);
  if (/\p{Cc}/u.test(normalizedName) || !lengthBetween(normalizedName, 40)) {
    errors.serviceName = fieldMessages.serviceName;
  }
  if (duration.trim() !== '' && !integerBetween(duration.trim(), 5, 600)) {
    errors.serviceDuration = fieldMessages.serviceDuration;
  }
  if (!integerBetween(price.trim(), 0, 1_000_000)) {
    errors.servicePrice = fieldMessages.servicePrice;
  }
  return errors;
};

// toServiceInput 把通過檢查的輸入轉成 API 本文；時間空白就不帶。
export const toServiceInput = ({ name, duration, price }: ServiceValues, priceIsStarting: boolean): DesignerServiceInput => ({
  name,
  ...(duration.trim() === '' ? {} : { durationMinutes: Number(duration) }),
  price: Number(price),
  priceIsStarting,
});
