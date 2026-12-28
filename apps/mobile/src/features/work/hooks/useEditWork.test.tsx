import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { act, renderHook, waitFor } from '@testing-library/react-native';
import type { ReactNode } from 'react';

import {
  getGetWorkQueryKey,
  getListDesignerWorksQueryKey,
  getListMyWorksQueryKey,
} from '@/api/gen/endpoints/work/work';

import { editInitial, useEditWork } from './useEditWork';

const json = (status: number, body: unknown) =>
  new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } });

const work = {
  id: 'w1',
  status: 'published' as const,
  description: '原本的描述',
  tags: [{ id: 't1', name: '層次剪' }],
  service: { id: 's1', name: '染髮', price: 3200, priceIsStarting: true },
  playbackUrl: 'https://video.example/w1.m3u8',
  coverUrl: 'https://video.example/w1.jpg',
  durationMs: 20_000,
  coverTimeMs: 4_000,
  unlisted: true,
  pinned: false,
  createdAt: '2026-12-01T00:00:00Z',
  designer: { userId: 'u1', displayName: 'Amber' },
};

describe('editInitial', () => {
  it('builds the form values from a work', () => {
    expect(editInitial(work)).toEqual({
      video: { uri: 'https://video.example/w1.m3u8', durationMs: 20_000 },
      coverTimeMs: 4_000,
      description: '原本的描述',
      tags: ['層次剪'],
      serviceId: 's1',
    });
  });

  it('is undefined for works that cannot be edited', () => {
    expect(editInitial({ ...work, status: 'processing' })).toBeUndefined();
    expect(editInitial({ ...work, playbackUrl: undefined })).toBeUndefined();
  });
});

describe('useEditWork', () => {
  let client: QueryClient;
  const wrapper = ({ children }: { children: ReactNode }) => <QueryClientProvider client={client}>{children}</QueryClientProvider>;
  const fetchMock = jest.fn();
  const originalFetch = global.fetch;
  beforeEach(() => {
    client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    fetchMock.mockReset();
    global.fetch = fetchMock as unknown as typeof fetch;
  });
  afterAll(() => {
    global.fetch = originalFetch;
  });

  it('saves and invalidates the work, my works and my designer page', async () => {
    fetchMock.mockImplementation(async (_url: string, init?: RequestInit) =>
      init?.method === 'PUT' ? json(200, { ...work, description: '新的描述' }) : json(200, work),
    );
    const invalidate = jest.spyOn(client, 'invalidateQueries');
    const { result } = await renderHook(() => useEditWork('w1', 'u1'), { wrapper });
    await waitFor(() => expect(result.current.initial?.description).toBe('原本的描述'));

    await act(() => result.current.save({ coverTimeMs: 5_000, description: '新的描述', tags: ['層次剪'] }));

    const put = fetchMock.mock.calls.find(([, init]) => init?.method === 'PUT');
    expect(put?.[0]).toMatch(/\/v1\/me\/works\/w1\/content$/);
    expect(JSON.parse(put?.[1].body)).toEqual({ coverTimeMs: 5_000, description: '新的描述', tags: ['層次剪'] });
    const keys = invalidate.mock.calls.map(([filters]) => JSON.stringify(filters?.queryKey));
    expect(keys).toEqual(
      expect.arrayContaining([
        JSON.stringify(getListMyWorksQueryKey()),
        JSON.stringify(getListDesignerWorksQueryKey('u1')),
        JSON.stringify(getGetWorkQueryKey('w1')),
      ]),
    );
  });

  it('turns errors into messages', async () => {
    fetchMock.mockImplementation(async (_url: string, init?: RequestInit) =>
      init?.method === 'PUT' ? json(409, { code: 'WORK_STATUS_CONFLICT', title: 'conflict' }) : json(200, work),
    );
    const { result } = await renderHook(() => useEditWork('w1', 'u1'), { wrapper });
    await waitFor(() => expect(result.current.initial).toBeDefined());
    await act(() => result.current.save({ coverTimeMs: 0, description: '', tags: ['層次剪'] }).catch(() => undefined));
    await waitFor(() => expect(result.current.error).toBe('作品狀態已經改變，請重新整理'));
  });
});
