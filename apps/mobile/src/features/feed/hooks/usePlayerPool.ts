import { useVideoPlayer, type VideoPlayer } from 'expo-video';
import { useCallback, useEffect, useMemo, useRef, useState } from 'react';

import type { Work } from '@/api/gen/models';

import { assignSlots, POOL_SIZE, slotOf } from '../slots';

// 渲染用的狀態：每個槽位換上哪支、是否已經載好。playerFor 只看這份，
// 所以槽位開始換影片（ready=false）時一定會重新渲染，不會回傳正在載別支的播放器。
type SlotView = { workId: string | null; ready: boolean };

const EMPTY: SlotView[] = Array.from({ length: POOL_SIZE }, () => ({ workId: null, ready: false }));

// 設定和倒回放在 hook 外：React Compiler 的 lint 不允許在 hook 裡修改 useVideoPlayer 回傳的物件。
const setupPlayer = (p: VideoPlayer) => {
  p.loop = true;
};

// 離開的那支回到開頭，下次滑回來從頭播。
function rewind(player: VideoPlayer) {
  player.currentTime = 0;
}

export function usePlayerPool(
  works: Work[],
  windowIndex: number, // 播放器視窗的中心：跟著畫面但有滯後（離視窗超過 0.6 頁才換，停下來時對齊），5 個槽位的範圍跟著它；播放那支仍在範圍內
  current: number, // 停下來的那支：只用來決定倒回（彈回來的不倒回）
  playIndex: number | null, // 要播第幾支；null 表示都不播（首頁不在前景、App 在背景、使用者暫停）
): { playerFor: (index: number) => VideoPlayer | null } {
  // 固定順序呼叫五次，不放在迴圈裡。
  const p0 = useVideoPlayer(null, setupPlayer);
  const p1 = useVideoPlayer(null, setupPlayer);
  const p2 = useVideoPlayer(null, setupPlayer);
  const p3 = useVideoPlayer(null, setupPlayer);
  const p4 = useVideoPlayer(null, setupPlayer);
  const players = useMemo(() => [p0, p1, p2, p3, p4], [p0, p1, p2, p3, p4]);

  const [view, setView] = useState<SlotView[]>(EMPTY);
  // 序號和每個槽位目前要的作品只在 effect 裡讀寫，不參與渲染。
  const assigned = useRef<{ workId: string | null; seq: number }[]>(
    Array.from({ length: POOL_SIZE }, () => ({ workId: null, seq: 0 })),
  );
  const previousCurrent = useRef(current);
  const previousPlayIndex = useRef<number | null>(playIndex);

  useEffect(() => {
    const wanted = assignSlots(windowIndex, works.length);
    const changes: { slot: number; workId: string | null }[] = [];
    wanted.forEach((index, slot) => {
      const work = index === null ? undefined : works[index];
      const workId = work?.id ?? null;
      const state = assigned.current[slot];
      if (state.workId === workId) return;

      // 用序號：replaceAsync 是非同步的，連續滑時舊的可能比新的晚完成。
      // 完成時序號已經不是最新的，就不採用，不然槽位會被標成「已就緒」卻放著別支影片。
      state.seq += 1;
      state.workId = workId;
      const seq = state.seq;
      changes.push({ slot, workId });
      const player = players[slot];
      player.pause();
      player
        .replaceAsync(work?.playbackUrl ?? null)
        .then(() => {
          if (assigned.current[slot].seq !== seq) return;
          setView((prev) => prev.map((v, i) => (i === slot ? { workId, ready: true } : v)));
        })
        .catch(() => {
          // 載入失敗：維持未就緒，那一格只顯示封面。
        });
    });
    if (changes.length > 0) {
      setView((prev) =>
        prev.map((v, i) => {
          const change = changes.find((c) => c.slot === i);
          return change ? { workId: change.workId, ready: false } : v;
        }),
      );
    }
  }, [works, windowIndex, players]);

  useEffect(() => {
    const playSlot = playIndex === null ? -1 : slotOf(playIndex);
    const playWork = playIndex === null ? undefined : works[playIndex];
    const shouldPlay = playWork !== undefined && view[playSlot].ready && view[playSlot].workId === playWork.id;

    players.forEach((player, slot) => {
      if (slot === playSlot && shouldPlay) player.play();
      else player.pause();
    });

    // 倒回只對還在槽位裡的那支：視窗跟著畫面移動，離開的那支可能已經被換掉，槽位現在放的是別支，不能動它。
    const rewindIndex = (index: number) => {
      const slot = slotOf(index);
      const work = works[index];
      if (work && assigned.current[slot].workId === work.id) rewind(players[slot]);
    };

    // current 換了（停下來）：舊的 current 回到開頭。
    const previous = previousCurrent.current;
    previousCurrent.current = current;
    if (previous !== current) rewindIndex(previous);

    // 播放的換成別支：被離開的那支回到開頭，但 current 例外：滑到一半又彈回來，要從原處接著播。
    // 暫停（null）不算離開。
    const left = previousPlayIndex.current;
    previousPlayIndex.current = playIndex;
    if (left !== null && playIndex !== null && left !== playIndex && left !== current) rewindIndex(left);
  }, [current, playIndex, view, works, players]);

  const playerFor = useCallback(
    (index: number): VideoPlayer | null => {
      const state = view[slotOf(index)];
      const work = works[index];
      if (!work || !state.ready || state.workId !== work.id) return null;
      return players[slotOf(index)];
    },
    [view, works, players],
  );

  return { playerFor };
}
