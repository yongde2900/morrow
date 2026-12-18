import { renderHook } from '@testing-library/react-native';
import { Image } from 'expo-image';

import type { Work } from '@/api/gen/models';

import { useCoverPrefetch } from './useCoverPrefetch';

jest.mock('expo-image', () => ({ Image: { prefetch: jest.fn() } }));

const prefetch = Image.prefetch as jest.Mock;

const makeWorks = (count: number) =>
  Array.from({ length: count }, (_, i) => ({ id: `w${i}`, coverUrl: `https://cdn/c${i}.jpg` }) as Work);

const requestedUrls = () => prefetch.mock.calls.flatMap(([urls]) => urls as string[]);

beforeEach(() => {
  prefetch.mockReset();
  prefetch.mockResolvedValue(true);
});

describe('useCoverPrefetch', () => {
  it('prefetches the covers of the next 5 works', async () => {
    await renderHook(() => useCoverPrefetch(makeWorks(10), 0));
    expect(requestedUrls()).toEqual([1, 2, 3, 4, 5].map((i) => `https://cdn/c${i}.jpg`));
    expect(prefetch).toHaveBeenCalledWith(expect.any(Array), 'memory-disk');
  });

  it('only requests the newly reachable cover when the on-screen work moves', async () => {
    const works = makeWorks(10);
    const { rerender } = await renderHook((p: { onScreen: number }) => useCoverPrefetch(works, p.onScreen), { initialProps: { onScreen: 0 } });
    prefetch.mockClear();
    await rerender({ onScreen: 1 });
    expect(requestedUrls()).toEqual(['https://cdn/c6.jpg']);
  });

  it('requests the covers that a new page makes reachable', async () => {
    const { rerender } = await renderHook((p: { works: Work[] }) => useCoverPrefetch(p.works, 3), { initialProps: { works: makeWorks(5) } });
    expect(requestedUrls()).toEqual(['https://cdn/c4.jpg']);
    prefetch.mockClear();
    await rerender({ works: makeWorks(12) });
    expect(requestedUrls()).toEqual([5, 6, 7, 8].map((i) => `https://cdn/c${i}.jpg`));
  });

  it('does not throw when a prefetch is rejected', async () => {
    prefetch.mockRejectedValue(new Error('offline'));
    await renderHook(() => useCoverPrefetch(makeWorks(10), 0));
    await Promise.resolve();
    expect(prefetch).toHaveBeenCalledTimes(1);
  });
});
