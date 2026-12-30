import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { act, renderHook, waitFor } from '@testing-library/react-native';
import type { ReactNode } from 'react';

import type { UploadDraft } from '../components/UploadForm';
import { startUpload } from '../upload';
import { useUploadWork } from './useUploadWork';

jest.mock('../upload', () => ({ startUpload: jest.fn() }));
const mockDelete = jest.fn();
const mockFile = jest.fn();
jest.mock('expo-file-system', () => ({
  File: class {
    constructor(uri: string) {
      mockFile(uri);
    }
    delete() {
      mockDelete();
    }
  },
}));

const draft: UploadDraft = {
  video: { uri: 'file:///v.mp4', durationMs: 30_000, width: 1080, height: 1920, sizeBytes: 500 },
  coverTimeMs: 1000,
  description: '夏天的顏色',
  tags: ['層次剪'],
  serviceId: 's1',
  draft: false,
};

const json = (status: number, body: unknown) =>
  new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } });
const created = () => json(201, { work: { id: 'w1' }, uploadUrl: 'https://upload.test/w1' });

const originalFetch = global.fetch;
const fetchMock = jest.fn<Promise<Response>, [string, RequestInit?]>();
const upload = { abort: jest.fn(async () => {}), resume: jest.fn() };
const handlers = () => jest.mocked(startUpload).mock.calls[0][2];
const requests = () => fetchMock.mock.calls.map(([url, init]) => `${init?.method} ${new URL(url).pathname}`);

beforeEach(() => {
  jest.clearAllMocks();
  jest.mocked(startUpload).mockReturnValue(upload);
  fetchMock.mockImplementation(async (_url, init) => (init?.method === 'POST' ? created() : new Response(null, { status: 204 })));
  global.fetch = fetchMock as unknown as typeof fetch;
});
afterAll(() => {
  global.fetch = originalFetch;
});

const setup = async () => {
  const client = new QueryClient({ defaultOptions: { queries: { gcTime: Infinity }, mutations: { gcTime: Infinity } } });
  const invalidate = jest.spyOn(client, 'invalidateQueries');
  const hook = await renderHook(() => useUploadWork(), {
    wrapper: ({ children }: { children: ReactNode }) => <QueryClientProvider client={client}>{children}</QueryClientProvider>,
  });
  return { ...hook, invalidate };
};

const submitted = async () => {
  const hook = await setup();
  await act(() => hook.result.current.submit(draft));
  await waitFor(() => expect(hook.result.current.state).toBe('uploading'));
  return hook;
};

describe('useUploadWork', () => {
  it('creates the work and uploads to the returned URL', async () => {
    const { result } = await submitted();

    expect(requests()).toEqual(['POST /v1/me/works']);
    expect(JSON.parse(fetchMock.mock.calls[0][1]!.body as string)).toEqual({
      sizeBytes: 500,
      coverTimeMs: 1000,
      tags: ['層次剪'],
      description: '夏天的顏色',
      serviceId: 's1',
      draft: false,
    });
    expect(startUpload).toHaveBeenCalledWith({ uri: 'file:///v.mp4', sizeBytes: 500 }, 'https://upload.test/w1', expect.anything());

    await act(() => handlers().onProgress(0.5));
    expect(result.current.progress).toBe(0.5);
  });

  it('creates the work as a draft when asked to', async () => {
    const { result } = await setup();
    await act(() => result.current.submit({ ...draft, draft: true }));
    await waitFor(() => expect(result.current.state).toBe('uploading'));
    expect(JSON.parse(fetchMock.mock.calls[0][1]!.body as string)).toMatchObject({ draft: true });
  });

  it('creates only one work when submitted twice', async () => {
    const { result } = await setup();
    await act(() => {
      result.current.submit(draft);
      result.current.submit(draft);
    });
    await waitFor(() => expect(result.current.state).toBe('uploading'));

    expect(requests()).toEqual(['POST /v1/me/works']);
  });

  it('is done when the upload succeeds and refreshes my works', async () => {
    const { result, invalidate } = await submitted();

    await act(() => handlers().onSuccess());

    expect(result.current.state).toBe('done');
    expect(invalidate).toHaveBeenCalledWith({ queryKey: ['/v1/me/works'] });
  });

  it('deletes the exported video file once the upload succeeds', async () => {
    await submitted();
    expect(mockDelete).not.toHaveBeenCalled();

    await act(() => handlers().onSuccess());

    expect(mockFile).toHaveBeenCalledWith('file:///v.mp4');
    expect(mockDelete).toHaveBeenCalledTimes(1);
  });

  it('is still done when the video file cannot be deleted', async () => {
    mockDelete.mockImplementationOnce(() => {
      throw new Error('gone');
    });
    const { result } = await submitted();

    await act(() => handlers().onSuccess());

    expect(result.current.state).toBe('done');
  });

  it('keeps the video file when the upload fails, is cancelled or the screen goes away', async () => {
    const { result, unmount } = await submitted();

    await act(() => handlers().onError(new Error('offline')));
    await act(() => result.current.cancel());
    await unmount();

    expect(mockDelete).not.toHaveBeenCalled();
  });

  it('fails without uploading when the work cannot be created, and can be submitted again', async () => {
    fetchMock.mockResolvedValueOnce(json(422, { code: 'INVALID_TAGS', title: 'invalid tags' }));
    const { result } = await setup();

    await act(() => result.current.submit(draft));
    await waitFor(() => expect(result.current.state).toBe('failed'));

    expect(result.current.error).toBe('請選 1 到 5 個風格標籤');
    expect(result.current.canRetry).toBe(false);
    expect(startUpload).not.toHaveBeenCalled();

    await act(() => result.current.submit(draft));
    await waitFor(() => expect(result.current.state).toBe('uploading'));
    expect(result.current.error).toBeUndefined();
  });

  it('deletes the work when the upload cannot start', async () => {
    jest.mocked(startUpload).mockImplementationOnce(() => {
      throw new Error('tus: unsupported environment');
    });
    const { result } = await setup();

    await act(() => result.current.submit(draft));
    await waitFor(() => expect(result.current.state).toBe('failed'));

    expect(requests()).toEqual(['POST /v1/me/works', 'DELETE /v1/me/works/w1']);
    expect(result.current.canRetry).toBe(false);
  });

  it('resumes the same upload after it fails', async () => {
    const { result } = await submitted();

    await act(() => handlers().onError(new Error('offline')));
    expect(result.current.state).toBe('failed');
    expect(result.current.error).toBe('上傳沒有完成，請確認網路後再試一次');
    expect(result.current.canRetry).toBe(true);

    await act(() => result.current.retry());

    expect(result.current.state).toBe('uploading');
    expect(upload.resume).toHaveBeenCalledTimes(1);
    expect(startUpload).toHaveBeenCalledTimes(1);
    expect(requests()).toEqual(['POST /v1/me/works']);
  });

  it('aborts the upload and deletes the work when cancelled', async () => {
    const { result } = await submitted();

    await act(() => result.current.cancel());

    expect(upload.abort).toHaveBeenCalled();
    expect(requests()).toEqual(['POST /v1/me/works', 'DELETE /v1/me/works/w1']);
    expect(result.current.state).toBe('idle');
    // 取消後晚到的回呼不能改變狀態。
    await act(() => handlers().onSuccess());
    expect(result.current.state).toBe('idle');
  });

  it('deletes the work without uploading when cancelled while it is being created', async () => {
    let respond: (response: Response) => void = () => {};
    fetchMock.mockImplementationOnce(() => new Promise((resolve) => (respond = resolve)));
    const { result } = await setup();
    await act(() => result.current.submit(draft));
    await waitFor(() => expect(fetchMock).toHaveBeenCalled());

    await act(() => result.current.cancel());
    await act(async () => respond(created()));

    await waitFor(() => expect(requests()).toEqual(['POST /v1/me/works', 'DELETE /v1/me/works/w1']));
    expect(startUpload).not.toHaveBeenCalled();
  });

  it('does not delete the work once the upload is done', async () => {
    const { result } = await submitted();
    await act(() => handlers().onSuccess());

    await act(() => result.current.cancel());

    expect(requests()).toEqual(['POST /v1/me/works']);
  });

  it('aborts the upload when the screen goes away', async () => {
    const { unmount } = await submitted();

    await unmount();

    expect(upload.abort).toHaveBeenCalled();
  });
});
