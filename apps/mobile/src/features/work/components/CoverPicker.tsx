import { useEvent, useEventListener } from 'expo';
import { useVideoPlayer, VideoView, type VideoPlayer } from 'expo-video';
import { useEffect, useEffectEvent, useImperativeHandle, useRef, useState, type Ref } from 'react';
import { Pressable, StyleSheet, Text, View, type GestureResponderEvent } from 'react-native';

import { colors, fonts } from '@/ui/theme';

import type { PickedVideo } from '../pickVideo';

export type CoverPickerHandle = {
  // 播放中就停下，回傳停住的位置；沒在播放時回傳 undefined（封面已經用 onChange 回報過）。
  stopPlayback: () => number | undefined;
};

export type CoverVideo = Pick<PickedVideo, 'uri' | 'durationMs'>;

type Props = {
  video: CoverVideo;
  initialMs?: number; // 編輯時停在原本的封面；沒給時用 defaultCoverTimeMs
  disabled?: boolean;
  onChange: (coverTimeMs: number) => void;
  ref?: Ref<CoverPickerHandle>;
};

// 預設封面是第 1 秒；影片不到 1 秒時用 0。
export const defaultCoverTimeMs = (durationMs: number) => (durationMs < 1000 ? 0 : 1000);

const formatTime = (ms: number) => `${Math.floor(ms / 60_000)}:${String(Math.floor(ms / 1000) % 60).padStart(2, '0')}`;

// 跳到那一格。寫在元件外：React Compiler 的 lint 不允許在元件裡直接改 hook 回傳的物件。
const seekTo = (player: VideoPlayer, ms: number) => {
  player.currentTime = ms / 1000;
};

// CoverPicker 是影片預覽和進度條：封面就是影片目前停的位置。
export function CoverPicker({ video, initialMs, disabled, onChange, ref }: Props) {
  const { durationMs } = video;
  // 封面要比影片長度小：server 遇到等於長度的值會改截倒數 1 秒。
  const lastMs = Math.max(Math.floor(durationMs) - 1, 0);
  const startMs = Math.min(initialMs ?? defaultCoverTimeMs(durationMs), lastMs);
  const [timeMs, setTimeMs] = useState(startMs);
  const [barWidth, setBarWidth] = useState(0);
  // 播放中（還沒被暫停、拖曳或停用）：只有這時 player 回報的時間才算數，避免拖曳後晚到的事件蓋掉選的位置。
  const following = useRef(false);
  const player = useVideoPlayer(video.uri, (p) => {
    p.muted = true;
    p.loop = false;
    p.timeUpdateEventInterval = 0.1;
    p.currentTime = startMs / 1000;
  });
  const { isPlaying } = useEvent(player, 'playingChange', { isPlaying: player.playing });

  const clamp = (ms: number) => Math.min(Math.max(Math.round(ms), 0), lastMs);
  const report = (ms: number) => {
    setTimeMs(ms);
    onChange(ms);
  };
  const stop = () => {
    following.current = false;
    player.pause();
  };

  const stopAndReport = () => {
    stop();
    const at = clamp(player.currentTime * 1000);
    report(at);
    return at;
  };
  const stopPlayback = () => (following.current ? stopAndReport() : undefined);
  useImperativeHandle(ref, () => ({ stopPlayback }));

  // 播放中只更新自己的畫面；停下時才回報，整張表單不必每 100ms 重畫。
  useEventListener(player, 'timeUpdate', ({ currentTime }) => {
    if (following.current) {
      setTimeMs(clamp(currentTime * 1000));
    }
  });
  // 播到結尾，或被系統中斷。
  useEventListener(player, 'playingChange', (event) => {
    if (!event.isPlaying && following.current) {
      following.current = false;
      report(clamp(player.currentTime * 1000));
    }
  });

  const stopOnDisable = useEffectEvent(stopPlayback);
  useEffect(() => {
    if (disabled) {
      stopOnDisable();
    }
  }, [disabled]);

  const seek = (ms: number) => {
    if (disabled) {
      return;
    }
    const next = clamp(ms);
    stop();
    seekTo(player, next);
    report(next);
  };

  const drag = (event: GestureResponderEvent) => {
    if (barWidth > 0) {
      seek((event.nativeEvent.locationX / barWidth) * durationMs);
    }
  };

  const toggle = () => {
    if (isPlaying) {
      stopAndReport();
      return;
    }
    // 停在結尾時 play() 沒有作用，從頭播。以 player 量到的長度為準，還沒有值時用選影片時的長度。
    const endMs = player.duration > 0 ? player.duration * 1000 : durationMs;
    if (player.currentTime * 1000 >= endMs - 100) {
      seekTo(player, 0);
    }
    following.current = true;
    player.play();
  };

  const progress = `${durationMs > 0 ? (timeMs / durationMs) * 100 : 0}%` as const;

  return (
    <View style={styles.container}>
      <View testID="cover-preview" style={styles.preview}>
        {/* allowsVideoFrameAnalysis：暫停時 iOS 的「原況文字」按鈕會蓋住預覽。 */}
        <VideoView
          player={player}
          style={StyleSheet.absoluteFill}
          contentFit="cover"
          nativeControls={false}
          allowsVideoFrameAnalysis={false}
        />
        <View style={styles.badge}>
          <Text style={styles.badgeText}>封面 {formatTime(timeMs)}</Text>
        </View>
        <Pressable
          accessibilityRole="button"
          accessibilityLabel={isPlaying ? '暫停' : '播放'}
          accessibilityState={{ disabled: !!disabled }}
          disabled={disabled}
          style={[styles.play, disabled && styles.dimmed]}
          onPress={toggle}>
          {isPlaying ? (
            <View style={styles.pauseIcon}>
              <View style={styles.pauseBar} />
              <View style={styles.pauseBar} />
            </View>
          ) : (
            <View style={styles.playIcon} />
          )}
        </Pressable>
      </View>

      <View style={styles.progress}>
        <Text style={[styles.time, styles.current]}>{formatTime(timeMs)}</Text>
        <View
          accessible
          accessibilityRole="adjustable"
          accessibilityLabel="封面時間"
          accessibilityState={{ disabled: !!disabled }}
          accessibilityValue={{
            min: 0,
            max: Math.floor(durationMs / 1000),
            now: Math.floor(timeMs / 1000),
            text: formatTime(timeMs),
          }}
          accessibilityActions={[{ name: 'increment' }, { name: 'decrement' }]}
          onAccessibilityAction={(event) => seek(timeMs + (event.nativeEvent.actionName === 'increment' ? 1000 : -1000))}
          style={[styles.bar, disabled && styles.dimmed]}
          onLayout={(event) => setBarWidth(event.nativeEvent.layout.width)}
          onStartShouldSetResponder={() => !disabled}
          onResponderGrant={drag}
          onResponderMove={drag}
          // 拖曳中不讓外層的 ScrollView 搶走手勢。
          onResponderTerminationRequest={() => false}>
          {/* pointerEvents="none"：locationX 一律相對於進度條本身。 */}
          <View pointerEvents="none" style={styles.fill}>
            <View style={styles.track} />
            <View style={[styles.played, { width: progress }]} />
            <View style={[styles.thumb, { left: progress }]} />
          </View>
        </View>
        <Text style={[styles.time, styles.total]}>{formatTime(durationMs)}</Text>
      </View>
    </View>
  );
}

const styles = StyleSheet.create({
  container: { gap: 8 },
  preview: { alignSelf: 'center', width: 180, aspectRatio: 9 / 16, borderRadius: 16, overflow: 'hidden', backgroundColor: colors.ink },
  badge: { position: 'absolute', left: 10, bottom: 10, height: 24, paddingHorizontal: 10, borderRadius: 12, justifyContent: 'center', backgroundColor: colors.surface, opacity: 0.9 },
  badgeText: { fontFamily: fonts.regular, fontSize: 12, color: colors.ink },
  play: { position: 'absolute', left: '50%', top: '50%', width: 56, height: 56, marginLeft: -28, marginTop: -28, borderRadius: 28, alignItems: 'center', justifyContent: 'center', backgroundColor: colors.surface, opacity: 0.9 },
  playIcon: { marginLeft: 4, borderTopWidth: 9, borderBottomWidth: 9, borderLeftWidth: 14, borderTopColor: 'transparent', borderBottomColor: 'transparent', borderLeftColor: colors.ink },
  pauseIcon: { flexDirection: 'row', gap: 4 },
  pauseBar: { width: 5, height: 18, borderRadius: 1, backgroundColor: colors.ink },
  dimmed: { opacity: 0.5 },
  progress: { flexDirection: 'row', alignItems: 'center', gap: 12 },
  time: { width: 36, fontFamily: fonts.regular, fontSize: 12, lineHeight: 16, fontVariant: ['tabular-nums'] },
  current: { color: colors.ink },
  total: { textAlign: 'right', color: colors.muted },
  bar: { flex: 1, height: 44 },
  fill: { flex: 1 },
  track: { position: 'absolute', left: 0, right: 0, top: 20, height: 4, borderRadius: 2, backgroundColor: colors.border },
  played: { position: 'absolute', left: 0, top: 20, height: 4, borderRadius: 2, backgroundColor: colors.accent },
  thumb: { position: 'absolute', top: 11, width: 22, height: 22, marginLeft: -11, borderRadius: 11, borderWidth: 3, borderColor: colors.surface, backgroundColor: colors.accent },
});
