import { act, renderHook } from '@testing-library/react-native';

import type { Work } from '@/api/gen/models';

import { usePlayerPool } from './usePlayerPool';

type FakePlayer = {
  loop: boolean;
  currentTime: number;
  play: jest.Mock;
  pause: jest.Mock;
  replaceAsync: jest.Mock;
  playing: boolean;
  resolvers: (() => void)[];
  rejecters: ((e: Error) => void)[];
};

const mockCreated: FakePlayer[] = [];

jest.mock('expo-video', () => {
  const React = require('react');
  return {
    useVideoPlayer: (_source: unknown, setup: (p: FakePlayer) => void) => {
      const ref = React.useRef(null);
      if (!ref.current) {
        const player: FakePlayer = {
          loop: false,
          currentTime: 5,
          playing: false,
          play: jest.fn(() => {
            player.playing = true;
          }),
          pause: jest.fn(() => {
            player.playing = false;
          }),
          resolvers: [],
          rejecters: [],
          replaceAsync: jest.fn(
            () =>
              new Promise<void>((resolve, reject) => {
                player.resolvers.push(resolve);
                player.rejecters.push(reject);
              }),
          ),
        };
        setup(player);
        mockCreated.push(player);
        ref.current = player;
      }
      return ref.current;
    },
  };
});

const works = Array.from({ length: 10 }, (_, i) => ({
  id: `w${i}`,
  playbackUrl: `https://v/${i}.m3u8`,
})) as Work[];

async function finish(player: FakePlayer, which: number) {
  await act(async () => {
    player.resolvers[which]();
  });
}

async function fail(player: FakePlayer, which: number) {
  await act(async () => {
    player.rejecters[which](new Error('load failed'));
  });
}

const playingCount = () => mockCreated.filter((p) => p.playing).length;

beforeEach(() => {
  mockCreated.length = 0;
});

describe('usePlayerPool', () => {
  it('creates exactly three players and keeps them across rerenders', async () => {
    const { rerender } = await renderHook((p: { c: number }) => usePlayerPool(works, p.c, true), {
      initialProps: { c: 0 },
    });
    await rerender({ c: 1 });
    await rerender({ c: 2 });
    expect(mockCreated).toHaveLength(3);
    expect(mockCreated.every((p) => p.loop)).toBe(true);
  });

  it('loads current and next, plays current only after it is ready', async () => {
    const { result } = await renderHook(() => usePlayerPool(works, 0, true));
    expect(mockCreated[0].replaceAsync).toHaveBeenCalledWith(works[0].playbackUrl);
    expect(mockCreated[1].replaceAsync).toHaveBeenCalledWith(works[1].playbackUrl);
    expect(result.current.playerFor(0)).toBeNull();
    expect(mockCreated[0].play).not.toHaveBeenCalled();

    await finish(mockCreated[0], 0);
    await finish(mockCreated[1], 0);
    expect(result.current.playerFor(0)).toBe(mockCreated[0]);
    expect(result.current.playerFor(1)).toBe(mockCreated[1]);
    expect(mockCreated[0].play).toHaveBeenCalled();
    expect(mockCreated[1].play).not.toHaveBeenCalled();
    expect(mockCreated[1].pause).toHaveBeenCalled();
  });

  it('does not let late older replaceAsync results win', async () => {
    const { result, rerender } = await renderHook((p: { c: number }) => usePlayerPool(works, p.c, true), {
      initialProps: { c: 0 },
    });
    for (const c of [1, 2, 3, 4]) {
      await rerender({ c });
      expect(playingCount()).toBeLessThanOrEqual(1);
    }
    // slot 0 held w0 -> w3 (pending: w0 older, w3 newer); slot 1: w1 -> w4; slot 2: w2 -> w5
    // Resolve the newest first, then the older ones last.
    for (const p of mockCreated) {
      for (let i = p.resolvers.length - 1; i >= 0; i--) {
        await finish(p, i);
        expect(playingCount()).toBeLessThanOrEqual(1);
      }
    }
    expect(result.current.playerFor(3)).toBe(mockCreated[0]);
    expect(result.current.playerFor(4)).toBe(mockCreated[1]);
    expect(result.current.playerFor(5)).toBe(mockCreated[2]);
    expect(result.current.playerFor(0)).toBeNull();
    expect(result.current.playerFor(1)).toBeNull();
    expect(result.current.playerFor(2)).toBeNull();
    expect(playingCount()).toBe(1);
    expect(mockCreated[1].playing).toBe(true);
  });

  it('an older result resolving last does not mark the slot ready', async () => {
    const { result, rerender } = await renderHook((p: { c: number }) => usePlayerPool(works, p.c, true), {
      initialProps: { c: 1 },
    });
    await rerender({ c: 4 }); // slot 0: w0 -> w3; slot 1: w1 -> w4; slot 2: w2 -> w5
    await finish(mockCreated[0], 0); // old w0 finishes while w3 is still loading
    expect(result.current.playerFor(3)).toBeNull();
    expect(result.current.playerFor(0)).toBeNull();
  });

  it('resumes only the current player when playing returns to true', async () => {
    const { rerender } = await renderHook((p: { playing: boolean }) => usePlayerPool(works, 0, p.playing), {
      initialProps: { playing: true },
    });
    await finish(mockCreated[0], 0);
    await finish(mockCreated[1], 0);
    await rerender({ playing: false });
    mockCreated.forEach((p) => p.play.mockClear());
    await rerender({ playing: true });
    expect(mockCreated[0].play).toHaveBeenCalledTimes(1);
    expect(mockCreated[1].play).not.toHaveBeenCalled();
    expect(mockCreated[2].play).not.toHaveBeenCalled();
  });

  it('pauses all players when playing becomes false', async () => {
    const { rerender } = await renderHook((p: { playing: boolean }) => usePlayerPool(works, 0, p.playing), {
      initialProps: { playing: true },
    });
    await finish(mockCreated[0], 0);
    mockCreated.forEach((p) => p.pause.mockClear());
    await rerender({ playing: false });
    expect(mockCreated[0].pause).toHaveBeenCalled();
    expect(mockCreated[1].pause).toHaveBeenCalled();
    expect(mockCreated[2].pause).toHaveBeenCalled();
    expect(playingCount()).toBe(0);
  });

  it('pauses and rewinds the previous player when moving 4 -> 5', async () => {
    const { rerender } = await renderHook((p: { c: number }) => usePlayerPool(works, p.c, true), {
      initialProps: { c: 4 },
    });
    // slots: 0 -> w3, 1 -> w4, 2 -> w5
    for (const p of mockCreated) await finish(p, 0);
    expect(mockCreated[1].play).toHaveBeenCalled();
    mockCreated[1].pause.mockClear();
    mockCreated[1].currentTime = 7;
    await rerender({ c: 5 });
    expect(mockCreated[1].pause).toHaveBeenCalled();
    expect(mockCreated[1].currentTime).toBe(0);
    // w5 lives in slot 2 and is already loaded, so it plays right away.
    expect(mockCreated[2].playing).toBe(true);
    expect(mockCreated[1].playing).toBe(false);
    expect(playingCount()).toBe(1);
  });

  it('stops handing out a player as soon as its slot starts loading another work', async () => {
    // Capture the value at render time: result.current is whatever the last render returned,
    // so a stale playerFor that never triggers a rerender shows up here.
    const { result, rerender } = await renderHook(
      (p: { c: number }) => usePlayerPool(works, p.c, true).playerFor(3),
      { initialProps: { c: 4 } },
    );
    for (const p of mockCreated) await finish(p, 0);
    expect(result.current).toBe(mockCreated[0]);

    await rerender({ c: 5 }); // slot 0 now loads w6; w6's replaceAsync is still pending
    expect(mockCreated[0].replaceAsync).toHaveBeenCalledTimes(2);
    expect(result.current).toBeNull();

    await finish(mockCreated[0], 1);
    expect(result.current).toBeNull();
  });

  it('keeps a slot not ready when replaceAsync rejects', async () => {
    const { result } = await renderHook(() => usePlayerPool(works, 0, true));
    await fail(mockCreated[0], 0);
    await finish(mockCreated[1], 0);
    expect(result.current.playerFor(0)).toBeNull();
    expect(mockCreated[0].play).not.toHaveBeenCalled();
    expect(result.current.playerFor(1)).toBe(mockCreated[1]);
  });
});
