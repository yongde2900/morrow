import { ApiError, ServiceUnavailableError, type ErrorCode } from '@/api/fetcher';

import { workErrorMessage } from './errors';

describe('workErrorMessage', () => {
  it.each<[ErrorCode, string]>([
    ['INVALID_DESCRIPTION', '作品描述最多 300 字、10 行'],
    ['INVALID_TAGS', '請選 1 到 5 個風格標籤'],
    ['INVALID_COVER_TIME', '封面時間不正確，請重新選擇'],
    ['VIDEO_TOO_LARGE', '影片檔案太大，請選 1 GB 以內的影片'],
    ['SERVICE_NOT_FOUND', '找不到這個服務，請重新選擇'],
    ['NOT_DESIGNER', '只有設計師可以上傳作品'],
    ['BAD_REQUEST', '發生錯誤，請稍後再試'],
  ])('maps %s', (code, message) => {
    expect(workErrorMessage(new ApiError(422, code, 'server title'))).toBe(message);
  });

  it('names the invalid tag from the problem detail', () => {
    const error = new ApiError(422, 'INVALID_TAG', 'invalid tag', { detail: '剪 髮' });
    expect(workErrorMessage(error)).toBe('標籤「剪 髮」不能用，標籤要 1 到 20 個字，不能有空白或 #');
  });

  it('does not name a tag when the problem has no detail', () => {
    expect(workErrorMessage(new ApiError(422, 'INVALID_TAG', 'invalid tag'))).toBe('標籤格式不正確');
  });

  it('asks to retry for errors that are not from the API', () => {
    expect(workErrorMessage(new TypeError('Network request failed'))).toBe('連線中斷，請再試一次');
    expect(workErrorMessage(new ServiceUnavailableError())).toBe('連線中斷，請再試一次');
  });
});
