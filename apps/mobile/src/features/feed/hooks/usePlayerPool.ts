import { useVideoPlayer, type VideoPlayer } from 'expo-video';
import { useCallback, useEffect, useRef, useState } from 'react';

import type { Work } from '@/api/gen/models';

import { assignSlots, POOL_SIZE, slotOf } from '../slots';

type SlotState = { workId: string | null; seq: number; ready: boolean };

const setupPlayer = (p: VideoPlayer) => {
  p.loop = true;
};

// 離開的那支回到開頭，下次滑回來從頭播。
function rewind(player: VideoPlayer) {
  player.currentTime = 0;
}

export function usePlayerPool(
  works: Work[],
  current: number,
  playing: boolean, // 首頁在前景、App 在前景、使用者沒有點暫停
): { playerFor: (index: number) => VideoPlayer | null } {
  // 固定順序呼叫三次，不放在迴圈裡。
  const p0 = useVideoPlayer(null, setupPlayer);
  const p1 = useVideoPlayer(null, setupPlayer);
  const p2 = useVideoPlayer(null, setupPlayer);
  const players = [p0, p1, p2];

  const slots = useRef<SlotState[]>(
    Array.from({ length: POOL_SIZE }, () => ({ workId: null, seq: 0, ready: false })),
  );
  const previousCurrent = useRef(current);
  const [readyVersion, setReadyVersion] = useState(0);

  useEffect(() => {
    const wanted = assignSlots(current, works.length);
    wanted.forEach((index, slot) => {
      const work = index === null ? undefined : works[index];
      const state = slots.current[slot];
      const workId = work?.id ?? null;
      if (state.workId === workId) return;

      // 用序號：replaceAsync 是非同步的，連續滑時舊的可能比新的晚完成。
      // 完成時序號已經不是最新的，就不採用，不然槽位會被標成「已就緒」卻放著別支影片。
      state.seq += 1;
      state.workId = workId;
      state.ready = false;
      const seq = state.seq;
      const player = players[slot];
      player.pause();
      player
        .replaceAsync(work?.playbackUrl ?? null)
        .then(() => {
          if (state.seq !== seq) return;
          state.ready = true;
          setReadyVersion((v) => v + 1);
        })
        .catch(() => {
          // 載入失敗：維持未就緒，那一格只顯示封面。
        });
    });
    // players 是穩定的（useVideoPlayer 只建立一次）。
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [works, current]);

  useEffect(() => {
    const currentSlot = slotOf(current);
    const state = slots.current[currentSlot];
    const shouldPlay = playing && state.ready && state.workId === (works[current]?.id ?? null);

    players.forEach((player, slot) => {
      if (slot === currentSlot && shouldPlay) player.play();
      else player.pause();
    });

    const previous = previousCurrent.current;
    previousCurrent.current = current;
    if (previous !== current) rewind(players[slotOf(previous)]);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [current, playing, readyVersion, works]);

  const playerFor = useCallback(
    (index: number): VideoPlayer | null => {
      const slot = slotOf(index);
      const state = slots.current[slot];
      const work = works[index];
      if (!work || !state.ready || state.workId !== work.id) return null;
      return players[slot];
    },
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [works, readyVersion],
  );

  return { playerFor };
}
