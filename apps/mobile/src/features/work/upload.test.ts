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

  describe('fileReader', () => {
    // 假的 XHR：把 uri 讀成 blob。
    const blob = { size: 10, slice: jest.fn((start: number, end: number) => `chunk ${start}-${end}`), close: jest.fn() };
    const xhrs: { responseType?: string; opened?: [string, string] }[] = [];
    const originalXHR = global.XMLHttpRequest;
    beforeEach(() => {
      xhrs.length = 0;
      blob.close.mockClear();
      global.XMLHttpRequest = class {
        responseType?: string;
        opened?: [string, string];
        response = blob;
        onload?: () => void;
        onerror?: (e: unknown) => void;
        constructor() {
          xhrs.push(this);
        }
        open(method: string, url: string) {
          this.opened = [method, url];
        }
        send() {
          this.onload?.();
        }
      } as unknown as typeof XMLHttpRequest;
    });
    afterEach(() => {
      global.XMLHttpRequest = originalXHR;
    });

    const fileReader = () => {
      startUpload(file, 'https://upload.test/1', handlers());
      return options().fileReader!;
    };

    it('reads the uri as a blob', async () => {
      const source = await fileReader().openFile({ uri: 'file:///v.mp4' } as never, 0);

      expect(xhrs[0]).toMatchObject({ responseType: 'blob', opened: ['GET', 'file:///v.mp4'] });
      expect(source.size).toBe(10);
    });

    it('slices like the built-in file source', async () => {
      const source = await fileReader().openFile({ uri: 'file:///v.mp4' } as never, 0);

      await expect(source.slice(0, 4)).resolves.toEqual({ value: 'chunk 0-4', done: false });
      await expect(source.slice(4, 10)).resolves.toEqual({ value: 'chunk 4-10', done: true });
    });

    it('closes the blob when the source is closed', async () => {
      const source = await fileReader().openFile({ uri: 'file:///v.mp4' } as never, 0);
      expect(blob.close).not.toHaveBeenCalled();

      source.close();

      expect(blob.close).toHaveBeenCalledTimes(1);
    });

    it('closes without error when the blob has no close', async () => {
      const source = await fileReader().openFile({ uri: 'file:///v.mp4' } as never, 0);
      const { close } = blob;
      (blob as { close?: unknown }).close = undefined;

      expect(() => source.close()).not.toThrow();
      blob.close = close;
    });

    it('closes the blob only once however often the source is closed', async () => {
      const source = await fileReader().openFile({ uri: 'file:///v.mp4' } as never, 0);

      source.close();
      source.close();

      expect(blob.close).toHaveBeenCalledTimes(1);
    });

    describe('closing the blob outside of tus success', () => {
      const openAt = (call: number) => {
        const opts = jest.mocked(Upload).mock.calls[call][1] as UploadOptions;
        return opts.fileReader!.openFile({ uri: 'file:///v.mp4' } as never, 0);
      };

      it('closes it on abort', async () => {
        const upload = startUpload(file, 'https://upload.test/1', handlers());
        await openAt(0);

        await upload.abort();

        expect(blob.close).toHaveBeenCalledTimes(1);
      });

      it('closes the old source and opens a new one on resume', async () => {
        const upload = startUpload(file, 'https://upload.test/1', handlers());
        await openAt(0);
        upload.resume();
        expect(blob.close).toHaveBeenCalledTimes(1);

        await openAt(1);

        expect(xhrs).toHaveLength(2);
      });

      it('closes it when the upload finally fails', async () => {
        startUpload(file, 'https://upload.test/1', handlers());
        await openAt(0);

        options().onError?.(new Error('offline'));

        expect(blob.close).toHaveBeenCalledTimes(1);
      });

      it('closes a source that finishes opening after the abort', async () => {
        const upload = startUpload(file, 'https://upload.test/1', handlers());
        await upload.abort();

        await openAt(0);

        expect(blob.close).toHaveBeenCalledTimes(1);
      });
    });

    it('rejects when the uri cannot be read', async () => {
      const reader = fileReader();
      global.XMLHttpRequest = class {
        open() {}
        send() {
          this.onerror?.(new Error('nope'));
        }
        onerror?: (e: unknown) => void;
      } as unknown as typeof XMLHttpRequest;

      await expect(reader.openFile({ uri: 'file:///missing.mp4' } as never, 0)).rejects.toThrow(/cannot fetch/);
    });
  });
});
