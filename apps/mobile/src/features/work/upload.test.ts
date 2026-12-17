import { Upload, type UploadOptions } from 'tus-js-client';

import { startUpload } from './upload';

const mockStart = jest.fn();
const mockAbort = jest.fn(async () => {});
jest.mock('tus-js-client', () => ({ Upload: jest.fn(() => ({ start: mockStart, abort: mockAbort })) }));

const file = { uri: 'file:///v.mp4', sizeBytes: 500 };
const handlers = () => ({ onProgress: jest.fn(), onSuccess: jest.fn(), onError: jest.fn() });
const options = () => jest.mocked(Upload).mock.calls[0][1] as UploadOptions;

beforeEach(() => jest.clearAllMocks());

describe('startUpload', () => {
  it('starts an upload to the given URL with retries', () => {
    startUpload(file, 'https://upload.test/1', handlers());

    expect(jest.mocked(Upload).mock.calls[0][0]).toEqual({ uri: 'file:///v.mp4' });
    expect(options()).toMatchObject({
      uploadUrl: 'https://upload.test/1',
      uploadSize: 500,
      retryDelays: [0, 1000, 3000, 5000, 10000],
    });
    expect(mockStart).toHaveBeenCalledTimes(1);
  });

  it('reports progress as a ratio and forwards success and error', () => {
    const h = handlers();
    startUpload(file, 'https://upload.test/1', h);
    const error = new Error('offline');

    options().onProgress?.(125, 500);
    options().onSuccess?.({} as never);
    options().onError?.(error);

    expect(h.onProgress).toHaveBeenCalledWith(0.25);
    expect(h.onSuccess).toHaveBeenCalled();
    expect(h.onError).toHaveBeenCalledWith(error);
  });

  // 新的 Upload 物件，自動重試次數才會重新計算；同一個 uploadUrl，tus 會先問 offset 再續傳。
  it('resumes with a new upload to the same URL', () => {
    startUpload(file, 'https://upload.test/1', handlers()).resume();

    expect(Upload).toHaveBeenCalledTimes(2);
    expect(jest.mocked(Upload).mock.calls[1][1]).toMatchObject({
      uploadUrl: 'https://upload.test/1',
      uploadSize: 500,
      retryDelays: [0, 1000, 3000, 5000, 10000],
    });
    expect(mockStart).toHaveBeenCalledTimes(2);
  });

  // 檔案還沒開好就取消時，tus 之後仍會開始送請求，要在送出前擋下。
  it('sends no request after being aborted', async () => {
    const upload = startUpload(file, 'https://upload.test/1', handlers());
    expect(() => options().onBeforeRequest?.({} as never)).not.toThrow();

    await upload.abort();
    mockAbort.mockClear();

    expect(() => options().onBeforeRequest?.({} as never)).toThrow();
    expect(mockAbort).toHaveBeenCalled();
  });
});
