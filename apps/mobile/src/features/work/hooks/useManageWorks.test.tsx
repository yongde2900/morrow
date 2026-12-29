import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { act, renderHook, waitFor } from '@testing-library/react-native';
import type { ReactNode } from 'react';

import { getListDesignerWorksQueryKey, getListMyWorksQueryKey } from '@/api/gen/endpoints/work/work';
import { ApiError } from '@/api/fetcher';

import { useManagedWorks, useWorkActions, workActionError } from './useManageWorks';

const json = (status: number, body: unknown) =>
  new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } });

const setup = () => {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false, gcTime: Infinity } } });
  const wrapper = ({ children }: { children: ReactNode }) => <QueryClientProvider client={client}>{children}</QueryClientProvider>;
  return { client, wrapper };
};

const urls = () => (global.fetch as jest.Mock).mock.calls.map(([url]) => String(url));

const originalFetch = global.fetch;
afterEach(() => {
  global.fetch = originalFetch;
});

describe('useManagedWorks', () => {
  it('sends the filter in the query string', async () => {
    global.fetch = jest.fn().mockResolvedValue(json(200, { items: [] }));
    const { wrapper } = setup();
    const { result } = await renderHook(() => useManagedWorks('unlisted'), { wrapper });

    await waitFor(() => expect(result.current.isLoading).toBe(false));
    expect(urls()).toEqual([expect.stringMatching(/\/v1\/me\/works\?filter=unlisted$/)]);
  });

  it("does not send a filter for 'all'", async () => {
    global.fetch = jest.fn().mockResolvedValue(json(200, { items: [] }));
    const { wrapper } = setup();
    const { result } = await renderHook(() => useManagedWorks('all'), { wrapper });

    await waitFor(() => expect(result.current.isLoading).toBe(false));
    expect(urls()).toEqual([expect.stringMatching(/\/v1\/me\/works$/)]);
  });
});

describe('useManagedWorks errors', () => {
  it('reports an error instead of an empty list when the request fails', async () => {
    global.fetch = jest.fn().mockResolvedValue(json(500, { code: 'INTERNAL', title: 'x' }));
    const { wrapper } = setup();
    const { result } = await renderHook(() => useManagedWorks('all'), { wrapper });

    await waitFor(() => expect(result.current.isError).toBe(true));
    expect(result.current.works).toEqual([]);
  });

  it('reports an error for a 2xx that is not 200', async () => {
    global.fetch = jest.fn().mockResolvedValue(new Response(null, { status: 204 }));
    const { wrapper } = setup();
    const { result } = await renderHook(() => useManagedWorks('all'), { wrapper });

    await waitFor(() => expect(result.current.isError).toBe(true));
  });
});

describe('useWorkActions', () => {
  const myKey = [...getListMyWorksQueryKey({ filter: 'hidden' }), 'infinite'];
  const designerKey = getListDesignerWorksQueryKey('u1');
  const seed = (client: QueryClient) => {
    client.setQueryData(myKey, { pages: [], pageParams: [] });
    client.setQueryData(designerKey, { items: [] });
  };
  const isStale = (client: QueryClient) =>
    client.getQueryState(myKey)?.isInvalidated === true && client.getQueryState(designerKey)?.isInvalidated === true;

  it('PATCHes the work and invalidates the my-works cache', async () => {
    global.fetch = jest.fn().mockResolvedValue(json(200, {}));
    const { client, wrapper } = setup();
    seed(client);
    const { result } = await renderHook(() => useWorkActions('u1'), { wrapper });

    await act(async () => {
      await result.current.update.mutateAsync({ workId: 'w1', data: { pinned: true } });
    });

    expect((global.fetch as jest.Mock).mock.calls[0][0]).toMatch(/\/v1\/me\/works\/w1$/);
    expect((global.fetch as jest.Mock).mock.calls[0][1].method).toBe('PATCH');
    expect(JSON.parse((global.fetch as jest.Mock).mock.calls[0][1].body)).toEqual({ pinned: true });
    expect(isStale(client)).toBe(true);
  });

  it('DELETEs the work and invalidates the my-works cache', async () => {
    global.fetch = jest.fn().mockResolvedValue(new Response(null, { status: 204 }));
    const { client, wrapper } = setup();
    seed(client);
    const { result } = await renderHook(() => useWorkActions('u1'), { wrapper });

    await act(async () => {
      await result.current.remove.mutateAsync({ workId: 'w1' });
    });

    expect((global.fetch as jest.Mock).mock.calls[0][1].method).toBe('DELETE');
    expect(isStale(client)).toBe(true);
  });

  it('only invalidates my works while the designer id is unknown', async () => {
    global.fetch = jest.fn().mockResolvedValue(json(200, {}));
    const { client, wrapper } = setup();
    seed(client);
    const { result } = await renderHook(() => useWorkActions(undefined), { wrapper });

    await act(async () => {
      await result.current.update.mutateAsync({ workId: 'w1', data: { pinned: true } });
    });

    expect(client.getQueryState(myKey)?.isInvalidated).toBe(true);
    expect(client.getQueryState(designerKey)?.isInvalidated).toBe(false);
  });
});

describe('workActionError', () => {
  it('maps known codes and falls back otherwise', () => {
    expect(workActionError(new ApiError(409, 'WORK_STATUS_CONFLICT', 'x'))).toBe('作品狀態已經改變，請重新整理');
    expect(workActionError(new ApiError(404, 'WORK_NOT_FOUND', 'x'))).toBe('這支作品已經不存在');
    expect(workActionError(new Error('boom'))).toBe('連線中斷，請再試一次');
    expect(workActionError(new ApiError(500, 'INTERNAL', 'x'))).toBe('發生錯誤，請稍後再試');
  });
});
