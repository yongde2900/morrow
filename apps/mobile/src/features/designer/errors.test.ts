import { ApiError, ServiceUnavailableError, type ErrorCode } from '@/api/fetcher';

import { designerErrorMessage } from './errors';

describe('designerErrorMessage', () => {
  it.each<[ErrorCode, string]>([
    ['INVALID_DISPLAY_NAME', '請填寫 1 到 30 個字的姓名或稱呼'],
    ['INVALID_SHOP_NAME', '請填寫 1 到 50 個字的店名'],
    ['INVALID_INSTAGRAM', 'Instagram 帳號只能有英文、數字、底線和句點，最多 30 個字'],
    ['INVALID_SKILLS', '請至少選一個擅長項目'],
    ['INVALID_LINE_ID', 'LINE ID 格式不正確'],
    ['INVALID_PHONE', '電話格式不正確'],
    ['INVALID_BOOKING_URL', '請輸入 https:// 開頭的網址'],
    ['INVALID_SERVICE_NAME', '服務名稱需要 1 到 40 個字'],
    ['INVALID_SERVICE_DURATION', '時間需要 5 到 600 分鐘'],
    ['INVALID_SERVICE_PRICE', '價格需要 0 到 1,000,000'],
    ['TOO_MANY_SERVICES', '最多 30 個服務項目'],
    ['APPLICATION_PENDING', '你已經有一筆申請在審核中'],
    ['ALREADY_DESIGNER', '你已經是設計師了'],
    ['BAD_REQUEST', '發生錯誤，請稍後再試'],
  ])('maps %s', (code, message) => {
    expect(designerErrorMessage(new ApiError(422, code, 'server title'))).toBe(message);
  });

  it('asks to try again later for other errors', () => {
    expect(designerErrorMessage(new TypeError('Network request failed'))).toBe('連線中斷，請再試一次');
  });

  it('asks to retry when the service is unavailable', () => {
    expect(designerErrorMessage(new ServiceUnavailableError())).toBe('連線中斷，請再試一次');
  });
});
