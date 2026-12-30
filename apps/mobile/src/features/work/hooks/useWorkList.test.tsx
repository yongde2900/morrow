import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { act, renderHook, waitFor } from '@testing-library/react-native';
import type { ReactNode } from 'react';

import type { Work } from '@/api/gen/models';

import { useWorkList } from './useWorkList';

const json = (status: number, body: unknown) =>
  new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } });

const wrapper = () => {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false, gcTime: Infinity } } });
  return function Wrapper({ children }: { children: ReactNode }) {
    return <QueryClientProvider client={client}>{children}</QueryClientProvider>;
  };
};

const work = (id: string, status: Work['status'], ageMs = 0): Work => ({
  id,
  status,
  description: '',
  tags: [],
  createdAt: new Date(Date.now() - ageMs).toISOString(),
  designer: { userId: 'u1', displayName: '小安' },
});

const minutes = (n: number) => n * 60_000;
const urls = () => (global.fetch as jest.Mock).mock.calls.map(([url]) => String(url));

const originalFetch = global.fetch;
afterEach(() => {
  global.fetch = originalFetch;
  jest.useRealTimers();
});

describe('useWorkList', () => {
  it("fetches /v1/me/works on the owner's own page", async () => {
    global.fetch = jest.fn().mockResolvedValue(json(200, { items: [work('w1', 'published')] }));
    const { result } = await renderHook(() => useWorkList('u1', true), { wrapper: wrapper() });

    await waitFor(() => expect(result.current.works).toHaveLength(1));
    expect(urls()).toEqual([expect.stringMatching(/\/v1\/me\/works$/)]);
  });

  it("fetches /v1/designers/{id}/works on someone else's page", async () => {
    global.fetch = jest.fn().mockResolvedValue(json(200, { items: [work('w1', 'published')] }));
    const { result } = await renderHook(() => useWorkList('u2', false), { wrapper: wrapper() });

    await waitFor(() => expect(result.current.works).toHaveLength(1));
    expect(urls()).toEqual([expect.stringMatching(/\/v1\/designers\/u2\/works$/)]);
  });

  it('loads the nextCursor page when fetching the next page', async () => {
    global.fetch = jest
      .fn()
      .mockResolvedValueOnce(json(200, { items: [work('w1', 'published')], nextCursor: 'c1' }))
      .mockResolvedValueOnce(json(200, { items: [work('w2', 'published')] }));
    const { result } = await renderHook(() => useWorkList('u1', true), { wrapper: wrapper() });
    await waitFor(() => expect(result.current.hasNextPage).toBe(true));

    await act(async () => {
      await result.current.fetchNextPage();
    });

    expect(urls()[1]).toMatch(/\/v1\/me\/works\?cursor=c1$/);
    await waitFor(() => expect(result.current.works.map((w) => w.id)).toEqual(['w1', 'w2']));
    expect(result.current.hasNextPage).toBe(false);
  });

  it('reports isFetchNextPageError when loading the next page fails', async () => {
    global.fetch = jest
      .fn()
      .mockResolvedValueOnce(json(200, { items: [work('w1', 'published')], nextCursor: 'c1' }))
      .mockRejectedValueOnce(new Error('network'));
    const { result } = await renderHook(() => useWorkList('u1', true), { wrapper: wrapper() });
    await waitFor(() => expect(result.current.hasNextPage).toBe(true));
    expect(result.current.isFetchNextPageError).toBe(false);

    await act(async () => {
      await result.current.fetchNextPage();
    });

    await waitFor(() => expect(result.current.isFetchNextPageError).toBe(true));
  });

  it('polls every 5 seconds while the owner has a recent processing work', async () => {
    jest.useFakeTimers({ doNotFake: ['nextTick', 'setImmediate'] });
    global.fetch = jest.fn().mockImplementation(async () => json(200, { items: [work('w1', 'processing', minutes(10))] }));
    const { result } = await renderHook(() => useWorkList('u1', true), { wrapper: wrapper() });
    await waitFor(() => expect(result.current.works).toHaveLength(1));
    expect(global.fetch).toHaveBeenCalledTimes(1);

    await act(async () => {
      jest.advanceTimersByTime(5000);
    });

    await waitFor(() => expect(global.fetch).toHaveBeenCalledTimes(2));
  });

  it('polls while an owner draft has no durationMs yet, and stops once it has one', async () => {
    jest.useFakeTimers({ doNotFake: ['nextTick', 'setImmediate'] });
    const draft = (durationMs?: number) => ({ ...work('w1', 'draft', minutes(10)), durationMs });
    global.fetch = jest
      .fn()
      .mockImplementationOnce(async () => json(200, { items: [draft()] }))
      .mockImplementation(async () => json(200, { items: [draft(20_000)] }));
    const { result } = await renderHook(() => useWorkList('u1', true), { wrapper: wrapper() });
    await waitFor(() => expect(result.current.works).toHaveLength(1));

    await act(async () => {
      jest.advanceTimersByTime(5000);
    });
    await waitFor(() => expect(global.fetch).toHaveBeenCalledTimes(2));

    await act(async () => {
      jest.advanceTimersByTime(30_000);
    });
    expect(global.fetch).toHaveBeenCalledTimes(2);
  });

  it('does not poll for a converted draft', async () => {
    jest.useFakeTimers({ doNotFake: ['nextTick', 'setImmediate'] });
    global.fetch = jest
      .fn()
      .mockImplementation(async () => json(200, { items: [{ ...work('w1', 'draft', minutes(10)), durationMs: 20_000 }] }));
    const { result } = await renderHook(() => useWorkList('u1', true), { wrapper: wrapper() });
    await waitFor(() => expect(result.current.works).toHaveLength(1));

    await act(async () => {
      jest.advanceTimersByTime(30_000);
    });

    expect(global.fetch).toHaveBeenCalledTimes(1);
  });

  it('does not poll when the only processing work is two hours old', async () => {
    jest.useFakeTimers({ doNotFake: ['nextTick', 'setImmediate'] });
    global.fetch = jest.fn().mockImplementation(async () => json(200, { items: [work('w1', 'processing', minutes(120))] }));
    const { result } = await renderHook(() => useWorkList('u1', true), { wrapper: wrapper() });
    await waitFor(() => expect(result.current.works).toHaveLength(1));

    await act(async () => {
      jest.advanceTimersByTime(30_000);
    });

    expect(global.fetch).toHaveBeenCalledTimes(1);
  });

  it("does not poll on someone else's page", async () => {
    jest.useFakeTimers({ doNotFake: ['nextTick', 'setImmediate'] });
    global.fetch = jest.fn().mockImplementation(async () => json(200, { items: [work('w1', 'processing', minutes(10))] }));
    const { result } = await renderHook(() => useWorkList('u2', false), { wrapper: wrapper() });
    await waitFor(() => expect(result.current.works).toHaveLength(1));

    await act(async () => {
      jest.advanceTimersByTime(30_000);
    });

    expect(global.fetch).toHaveBeenCalledTimes(1);
  });

  it('keeps the same works array across renders while the data has not changed', async () => {
    global.fetch = jest.fn().mockResolvedValue(json(200, { items: [work('w1', 'published')] }));
    const { result, rerender } = await renderHook(() => useWorkList('u1', true), { wrapper: wrapper() });
    await waitFor(() => expect(result.current.works).toHaveLength(1));

    const before = result.current.works;
    await rerender({});

    expect(result.current.works).toBe(before);
  });
});
