import { ApiError, ServiceUnavailableError } from '@/api/fetcher';

import { designerErrorMessage } from './errors';

describe('designerErrorMessage', () => {
  it.each([
    ['INVALID_DISPLAY_NAME', '請填寫 1 到 30 個字的姓名或稱呼'],
    ['INVALID_SHOP_NAME', '請填寫 1 到 50 個字的店名'],
    ['INVALID_INSTAGRAM', 'Instagram 帳號只能有英文、數字、底線和句點，最多 30 個字'],
    ['INVALID_SKILLS', '請至少選一個擅長項目'],
    ['APPLICATION_PENDING', '你已經有一筆申請在審核中'],
    ['ALREADY_DESIGNER', '你已經是設計師了'],
    ['BAD_REQUEST', '發生錯誤，請稍後再試'],
  ])('maps %s', (code, message) => {
    expect(designerErrorMessage(new ApiError(422, code, 'server title'))).toBe(message);
  });

  it('reports a connection problem for other errors', () => {
    expect(designerErrorMessage(new TypeError('Network request failed'))).toBe('無法連線，請檢查網路');
  });

  it('asks to retry when the service is unavailable', () => {
    expect(designerErrorMessage(new ServiceUnavailableError())).toBe('連線中斷，請再試一次');
  });
});
