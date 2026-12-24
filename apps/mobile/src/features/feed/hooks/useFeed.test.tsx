import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { act, renderHook, waitFor } from '@testing-library/react-native';
import type { ReactNode } from 'react';

import type { Work } from '@/api/gen/models';

import { useFeed } from './useFeed';

const mockGetFeed = jest.fn();
jest.mock('@/api/gen/endpoints/feed/feed', () => ({
  getFeed: (...args: unknown[]) => mockGetFeed(...args),
  getGetFeedQueryKey: () => ['/v1/feed'],
}));

const wrapper = () => {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false, gcTime: Infinity } } });
  return function Wrapper({ children }: { children: ReactNode }) {
    return <QueryClientProvider client={client}>{children}</QueryClientProvider>;
  };
};

const work = (id: string): Work => ({
  id,
  status: 'published',
  description: '',
  tags: [],
  createdAt: '2026-12-01T00:00:00Z',
  designer: { userId: 'u1', displayName: '小安' },
});

describe('useFeed', () => {
  beforeEach(() => mockGetFeed.mockReset());

  it('has a next page when the first page carries nextCursor', async () => {
    mockGetFeed.mockResolvedValue({ status: 200, data: { items: [work('w1')], nextCursor: 'c1' } });
    const { result } = await renderHook(() => useFeed(), { wrapper: wrapper() });

    await waitFor(() => expect(result.current.hasNextPage).toBe(true));
    expect(mockGetFeed.mock.calls[0][0]).toBeUndefined();
  });

  it('fetches the next page with the cursor and joins the pages', async () => {
    mockGetFeed
      .mockResolvedValueOnce({ status: 200, data: { items: [work('w1')], nextCursor: 'c1' } })
      .mockResolvedValueOnce({ status: 200, data: { items: [work('w2')] } });
    const { result } = await renderHook(() => useFeed(), { wrapper: wrapper() });
    await waitFor(() => expect(result.current.hasNextPage).toBe(true));

    await act(async () => {
      result.current.fetchNextPage();
    });

    expect(mockGetFeed.mock.calls[1][0]).toEqual({ cursor: 'c1' });
    await waitFor(() => expect(result.current.works.map((w) => w.id)).toEqual(['w1', 'w2']));
    expect(result.current.hasNextPage).toBe(false);
  });

  it('keeps the works array stable when rerendered without new data', async () => {
    mockGetFeed.mockResolvedValue({ status: 200, data: { items: [work('w1')] } });
    const { result, rerender } = await renderHook(() => useFeed(), { wrapper: wrapper() });
    await waitFor(() => expect(result.current.works).toHaveLength(1));

    const before = result.current.works;
    await rerender({});

    expect(result.current.works).toBe(before);
  });

  it('reports an error when the first page fails', async () => {
    mockGetFeed.mockResolvedValue({ status: 500, data: { code: 'INTERNAL' } });
    const { result } = await renderHook(() => useFeed(), { wrapper: wrapper() });

    await waitFor(() => expect(result.current.isError).toBe(true));
    expect(result.current.works).toEqual([]);
  });

  it('keeps the works and no error when the second page fails', async () => {
    mockGetFeed
      .mockResolvedValueOnce({ status: 200, data: { items: [work('w1')], nextCursor: 'c1' } })
      .mockResolvedValueOnce({ status: 500, data: { code: 'INTERNAL' } });
    const { result } = await renderHook(() => useFeed(), { wrapper: wrapper() });
    await waitFor(() => expect(result.current.hasNextPage).toBe(true));

    await act(async () => {
      result.current.fetchNextPage();
    });

    await waitFor(() => expect(mockGetFeed).toHaveBeenCalledTimes(2));
    await waitFor(() => expect(result.current.isFetchingNextPage).toBe(false));
    expect(result.current.isError).toBe(false);
    expect(result.current.works.map((w) => w.id)).toEqual(['w1']);
  });
});
