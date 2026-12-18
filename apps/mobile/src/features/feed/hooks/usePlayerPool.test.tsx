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
    player.resolvers[which]?.();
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
  it('creates exactly five players and keeps them across rerenders', async () => {
    const { rerender } = await renderHook((p: { c: number }) => usePlayerPool(works, p.c, p.c, p.c), {
      initialProps: { c: 0 },
    });
    await rerender({ c: 1 });
    await rerender({ c: 2 });
    expect(mockCreated).toHaveLength(5);
    expect(mockCreated.every((p) => p.loop)).toBe(true);
  });

  it('loads current and next, plays current only after it is ready', async () => {
    const { result } = await renderHook(() => usePlayerPool(works, 0, 0, 0));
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
    const { result, rerender } = await renderHook((p: { c: number }) => usePlayerPool(works, p.c, p.c, p.c), {
      initialProps: { c: 0 },
    });
    for (const c of [1, 2, 3, 4]) {
      await rerender({ c });
      expect(playingCount()).toBeLessThanOrEqual(1);
    }
    // slot 0 held w0 -> w5 (pending: w0 older, w5 newer); slot 1: w1 -> w6; slot 2: w2 -> w7; slots 3, 4 keep w3, w4
    // Resolve the newest first, then the older ones last.
    for (const p of mockCreated) {
      for (let i = p.resolvers.length - 1; i >= 0; i--) {
        await finish(p, i);
        expect(playingCount()).toBeLessThanOrEqual(1);
      }
    }
    expect(result.current.playerFor(5)).toBe(mockCreated[0]);
    expect(result.current.playerFor(6)).toBe(mockCreated[1]);
    expect(result.current.playerFor(7)).toBe(mockCreated[2]);
    expect(result.current.playerFor(3)).toBe(mockCreated[3]);
    expect(result.current.playerFor(4)).toBe(mockCreated[4]);
    expect(result.current.playerFor(0)).toBeNull();
    expect(result.current.playerFor(1)).toBeNull();
    expect(result.current.playerFor(2)).toBeNull();
    expect(playingCount()).toBe(1);
    expect(mockCreated[4].playing).toBe(true);
  });

  it('an older result resolving last does not mark the slot ready', async () => {
    const { result, rerender } = await renderHook((p: { c: number }) => usePlayerPool(works, p.c, p.c, p.c), {
      initialProps: { c: 1 },
    });
    await rerender({ c: 6 }); // slot 0: w0 -> w5; slot 1: w1 -> w6; slot 2: w2 -> w7
    await finish(mockCreated[0], 0); // old w0 finishes while w5 is still loading
    expect(result.current.playerFor(5)).toBeNull();
    expect(result.current.playerFor(0)).toBeNull();
  });

  it('resumes only the current player when playIndex returns from null', async () => {
    const { rerender } = await renderHook((p: { playing: boolean }) => usePlayerPool(works, 0, 0, p.playing ? 0 : null), {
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

  it('pauses all players when playIndex becomes null', async () => {
    const { rerender } = await renderHook((p: { playing: boolean }) => usePlayerPool(works, 0, 0, p.playing ? 0 : null), {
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
    const { rerender } = await renderHook((p: { c: number }) => usePlayerPool(works, p.c, p.c, p.c), {
      initialProps: { c: 4 },
    });
    // slots: 0 -> w5, 1 -> w6, 2 -> w7, 3 -> w3, 4 -> w4
    for (const p of mockCreated) await finish(p, 0);
    expect(mockCreated[4].play).toHaveBeenCalled();
    mockCreated[4].pause.mockClear();
    mockCreated[4].currentTime = 7;
    await rerender({ c: 5 });
    expect(mockCreated[4].pause).toHaveBeenCalled();
    expect(mockCreated[4].currentTime).toBe(0);
    // w5 lives in slot 0 and is already loaded, so it plays right away.
    expect(mockCreated[0].playing).toBe(true);
    expect(mockCreated[4].playing).toBe(false);
    expect(playingCount()).toBe(1);
  });

  it('stops handing out a player as soon as its slot starts loading another work', async () => {
    // Capture the value at render time: result.current is whatever the last render returned,
    // so a stale playerFor that never triggers a rerender shows up here.
    const { result, rerender } = await renderHook(
      (p: { c: number }) => usePlayerPool(works, p.c, p.c, p.c).playerFor(3),
      { initialProps: { c: 4 } },
    );
    for (const p of mockCreated) await finish(p, 0);
    expect(result.current).toBe(mockCreated[3]);

    await rerender({ c: 5 }); // slot 3 now loads w8; w8's replaceAsync is still pending
    expect(mockCreated[3].replaceAsync).toHaveBeenCalledTimes(2);
    expect(result.current).toBeNull();

    await finish(mockCreated[3], 1);
    expect(result.current).toBeNull();
  });

  it('keeps a slot not ready when replaceAsync rejects', async () => {
    const { result } = await renderHook(() => usePlayerPool(works, 0, 0, 0));
    await fail(mockCreated[0], 0);
    await finish(mockCreated[1], 0);
    expect(result.current.playerFor(0)).toBeNull();
    expect(mockCreated[0].play).not.toHaveBeenCalled();
    expect(result.current.playerFor(1)).toBe(mockCreated[1]);
  });

  it('plays the on-screen work as soon as playIndex moves to a ready one, while current stays', async () => {
    const { rerender } = await renderHook((p: { play: number | null }) => usePlayerPool(works, p.play ?? 0, 0, p.play), {
      initialProps: { play: 0 as number | null },
    });
    for (const p of mockCreated) await finish(p, 0);
    expect(mockCreated[0].playing).toBe(true);

    await rerender({ play: 1 });
    expect(mockCreated[1].playing).toBe(true);
    expect(mockCreated[0].playing).toBe(false);
    expect(playingCount()).toBe(1);
  });

  it('does not play an on-screen work that is not ready yet', async () => {
    const { rerender } = await renderHook((p: { play: number | null }) => usePlayerPool(works, p.play ?? 0, 0, p.play), {
      initialProps: { play: 0 as number | null },
    });
    await finish(mockCreated[0], 0);
    await rerender({ play: 1 });
    expect(playingCount()).toBe(0);
    await finish(mockCreated[1], 0);
    expect(mockCreated[1].playing).toBe(true);
  });

  it('resumes the same work without rewinding when playIndex snaps back to current', async () => {
    const { rerender } = await renderHook((p: { play: number | null }) => usePlayerPool(works, p.play ?? 0, 0, p.play), {
      initialProps: { play: 0 as number | null },
    });
    for (const p of mockCreated) await finish(p, 0);
    mockCreated[0].currentTime = 7;
    await rerender({ play: 1 });
    await rerender({ play: 0 });
    expect(mockCreated[0].currentTime).toBe(7);
    expect(mockCreated[0].playing).toBe(true);
    expect(mockCreated[1].playing).toBe(false);
  });

  it('rewinds a played work that is left for another index while current is elsewhere', async () => {
    const { rerender } = await renderHook((p: { play: number | null }) => usePlayerPool(works, p.play ?? 0, 0, p.play), {
      initialProps: { play: 0 as number | null },
    });
    for (const p of mockCreated) await finish(p, 0);
    await rerender({ play: 1 });
    mockCreated[1].currentTime = 6;
    await rerender({ play: 2 });
    expect(mockCreated[1].currentTime).toBe(0);
  });

  it('does not rewind when playIndex becomes null (paused)', async () => {
    const { rerender } = await renderHook((p: { play: number | null }) => usePlayerPool(works, p.play ?? 0, 0, p.play), {
      initialProps: { play: 0 as number | null },
    });
    for (const p of mockCreated) await finish(p, 0);
    mockCreated[0].currentTime = 7;
    await rerender({ play: null });
    expect(mockCreated[0].currentTime).toBe(7);
    expect(playingCount()).toBe(0);
  });

  it('preloads one behind and three ahead', async () => {
    await renderHook(() => usePlayerPool(works, 4, 4, 4));
    const urls = mockCreated.map((p) => p.replaceAsync.mock.calls[0][0]).sort();
    expect(urls).toEqual([3, 4, 5, 6, 7].map((i) => works[i].playbackUrl).sort());
  });

  it('never plays when the on-screen cell is the end cell', async () => {
    const five = works.slice(0, 5);
    const { rerender } = await renderHook((p: { w: number; c: number; play: number }) => usePlayerPool(five, p.w, p.c, p.play), {
      initialProps: { w: 0, c: 0, play: 0 },
    });
    for (const p of mockCreated) await finish(p, 0);
    await rerender({ w: 4, c: 4, play: 4 }); // slot 0 held w0 and is now reassigned to null (index 5)
    for (const p of mockCreated) {
      for (let i = 0; i < p.resolvers.length; i++) await finish(p, i);
    }
    expect(mockCreated[4].playing).toBe(true);
    mockCreated.forEach((p) => p.play.mockClear());
    await rerender({ w: 5, c: 4, play: 5 }); // END cell: index 5 is past the last work
    expect(mockCreated.every((p) => p.play.mock.calls.length === 0)).toBe(true);
    expect(playingCount()).toBe(0);
  });

  it('starts an earlier work from 0 when swiping back to it', async () => {
    const { rerender } = await renderHook((p: { w: number; c: number; play: number }) => usePlayerPool(works, p.w, p.c, p.play), {
      initialProps: { w: 1, c: 1, play: 1 },
    });
    for (const p of mockCreated) await finish(p, 0);
    mockCreated[1].currentTime = 9;
    await rerender({ w: 0, c: 1, play: 0 }); // dragging back: w0 takes the screen
    expect(mockCreated[0].playing).toBe(true);
    expect(mockCreated[1].playing).toBe(false);
    await rerender({ w: 0, c: 0, play: 0 }); // settled on w0
    expect(mockCreated[1].currentTime).toBe(0);
    expect(mockCreated[0].playing).toBe(true);
    expect(playingCount()).toBe(1);
  });

  describe('window follows the on-screen work', () => {
    const useChained = (p: { w: number; c: number }) => usePlayerPool(works, p.w, p.c, p.w);

    it('moves the window with every on-screen change, with no settle in between', async () => {
      const { result, rerender } = await renderHook(useChained, { initialProps: { w: 0, c: 0 } });
      for (const p of mockCreated) await finish(p, 0);

      for (const w of [1, 2, 3]) {
        await rerender({ w, c: 0 }); // on-screen moves, current (rest) stays at 0
        // The work three ahead is requested in the slot it maps to.
        const slot = mockCreated[(w + 3) % 5];
        expect(slot.replaceAsync).toHaveBeenLastCalledWith(works[w + 3].playbackUrl);
        for (const p of mockCreated) {
          for (let i = 0; i < p.resolvers.length; i++) await finish(p, i);
        }
        // The window is exactly [w - 1, w + 3]: those are handed out, the one that fell out is not.
        for (let i = w - 1; i <= w + 3; i++) expect(result.current.playerFor(i)).toBe(mockCreated[i % 5]);
        expect(result.current.playerFor(w - 2)).toBeNull();
        expect(mockCreated[w % 5].playing).toBe(true);
        expect(playingCount()).toBe(1);
      }
    });

    it('window 2-6 when work 3 takes the screen: loads 6 into the slot that held 1', async () => {
      const { rerender } = await renderHook(useChained, { initialProps: { w: 1, c: 1 } }); // holds 0..4
      for (const p of mockCreated) await finish(p, 0);
      await rerender({ w: 2, c: 1 }); // window 1..5
      await rerender({ w: 3, c: 1 }); // window 2..6
      expect(mockCreated[1].replaceAsync).toHaveBeenLastCalledWith(works[6].playbackUrl); // slot of w1
    });

    it('does not rewind on a snap-back before the scroll settles', async () => {
      const { rerender } = await renderHook(useChained, { initialProps: { w: 0, c: 0 } });
      for (const p of mockCreated) await finish(p, 0);
      mockCreated[0].currentTime = 7;
      await rerender({ w: 1, c: 0 });
      await rerender({ w: 0, c: 0 });
      expect(mockCreated[0].currentTime).toBe(7);
      expect(mockCreated[0].playing).toBe(true);
      expect(playingCount()).toBe(1);
    });

    it('rewinds the work that was left after a back-swipe settles', async () => {
      const { rerender } = await renderHook(useChained, { initialProps: { w: 3, c: 3 } }); // holds 2..6
      for (const p of mockCreated) await finish(p, 0);
      mockCreated[3].currentTime = 8;
      await rerender({ w: 2, c: 3 }); // back one; window 1..5, w6 evicted
      expect(mockCreated[3].currentTime).toBe(8); // still the rest work: it could snap back
      await rerender({ w: 2, c: 2 }); // settled on w2
      expect(mockCreated[3].currentTime).toBe(0);
    });

    it('rewinds a work left mid-chain that is not the rest work', async () => {
      const { rerender } = await renderHook(useChained, { initialProps: { w: 0, c: 0 } });
      for (const p of mockCreated) await finish(p, 0);
      await rerender({ w: 1, c: 0 });
      mockCreated[1].currentTime = 6;
      await rerender({ w: 2, c: 0 });
      expect(mockCreated[1].currentTime).toBe(0);
    });

    it('does not rewind a slot that already holds another work when the rest work settles', async () => {
      const { rerender } = await renderHook(useChained, { initialProps: { w: 0, c: 0 } });
      for (const p of mockCreated) await finish(p, 0);
      for (const w of [1, 2, 3, 4, 5]) await rerender({ w, c: 0 });
      for (const p of mockCreated) {
        for (let i = 0; i < p.resolvers.length; i++) await finish(p, i);
      }
      // slot 0 held w0 (the rest work) but now holds w5, which is playing.
      expect(mockCreated[0].playing).toBe(true);
      mockCreated[0].currentTime = 9;
      await rerender({ w: 5, c: 5 });
      expect(mockCreated[0].currentTime).toBe(9);
      expect(mockCreated[0].playing).toBe(true);
    });
  });
});
