import { getThumbnailAsync } from 'expo-video-thumbnails';
import { useEffect, useRef, useState } from 'react';
import { Image, StyleSheet, Text, View, type LayoutChangeEvent } from 'react-native';

import { colors, fonts } from '@/ui/theme';

import type { PickedVideo } from '../pickVideo';

type Props = { video: PickedVideo; disabled?: boolean; onChange: (coverTimeMs: number) => void };

// 預設封面是第 1 秒；影片不到 1 秒時用 0。
export const defaultCoverTimeMs = (durationMs: number) => (durationMs < 1000 ? 0 : 1000);

const step = 1000;
const formatTime = (ms: number) => `${Math.floor(ms / 60_000)}:${String(Math.floor(ms / 1000) % 60).padStart(2, '0')}`;

// CoverPicker 是封面預覽和選秒數的滑桿，只在放開時產生那一秒的畫面。
// 沒有用滑桿套件：只需要一條單一值的軌道，自己用 responder 處理。
export function CoverPicker({ video, disabled, onChange }: Props) {
  const [timeMs, setTimeMs] = useState(defaultCoverTimeMs(video.durationMs));
  const [frame, setFrame] = useState<string>();
  const [width, setWidth] = useState(0);
  const latest = useRef(0);

  const show = async (time: number) => {
    const request = ++latest.current;
    try {
      const { uri } = await getThumbnailAsync(video.uri, { time });
      if (request === latest.current) {
        setFrame(uri);
      }
    } catch {
      // 產生失敗時保留上一張畫面；選的秒數照常回報，封面由 server 依秒數截取。
    }
  };

  // 換影片時產生預設那一秒的畫面；之後由 commit 負責。
  useEffect(() => {
    const request = ++latest.current;
    getThumbnailAsync(video.uri, { time: defaultCoverTimeMs(video.durationMs) })
      .then(({ uri }) => request === latest.current && setFrame(uri))
      .catch(() => {});
  }, [video.uri, video.durationMs]);

  const clamp = (ms: number) => Math.min(video.durationMs, Math.max(0, Math.round(ms)));
  const fromX = (x: number) => (width > 0 ? clamp((x / width) * video.durationMs) : timeMs);
  const commit = (ms: number) => {
    setTimeMs(ms);
    onChange(ms);
    show(ms);
  };

  const ratio = video.durationMs > 0 ? timeMs / video.durationMs : 0;

  return (
    <View style={styles.container}>
      <View style={styles.preview}>
        {frame ? <Image testID="cover-preview" source={{ uri: frame }} style={styles.image} /> : null}
      </View>
      <Text style={styles.time}>
        封面 {formatTime(timeMs)} / {formatTime(video.durationMs)}
      </Text>
      <View
        testID="cover-slider"
        accessibilityRole="adjustable"
        accessibilityLabel="封面時間"
        accessibilityValue={{ min: 0, max: video.durationMs, now: timeMs, text: formatTime(timeMs) }}
        accessibilityActions={[{ name: 'increment' }, { name: 'decrement' }]}
        onAccessibilityAction={(event) => {
          if (!disabled) {
            commit(clamp(timeMs + (event.nativeEvent.actionName === 'increment' ? step : -step)));
          }
        }}
        style={styles.slider}
        onLayout={(event: LayoutChangeEvent) => setWidth(event.nativeEvent.layout.width)}
        onStartShouldSetResponder={() => !disabled}
        onResponderGrant={(event) => setTimeMs(fromX(event.nativeEvent.locationX))}
        onResponderMove={(event) => setTimeMs(fromX(event.nativeEvent.locationX))}
        onResponderRelease={(event) => commit(fromX(event.nativeEvent.locationX))}>
        {/* pointerEvents none：觸碰的座標才是相對於軌道。 */}
        <View pointerEvents="none" style={styles.track}>
          <View style={[styles.fill, { width: `${ratio * 100}%` }]} />
        </View>
        <View pointerEvents="none" style={[styles.thumb, { left: `${ratio * 100}%` }, disabled && styles.thumbDisabled]} />
      </View>
    </View>
  );
}

const styles = StyleSheet.create({
  container: { gap: 8 },
  preview: { width: 120, aspectRatio: 9 / 16, borderRadius: 12, overflow: 'hidden', backgroundColor: colors.divider },
  image: { width: '100%', height: '100%' },
  time: { fontFamily: fonts.regular, fontSize: 13, color: colors.muted },
  slider: { height: 44, justifyContent: 'center' },
  track: { height: 4, borderRadius: 2, backgroundColor: colors.border },
  fill: { height: 4, borderRadius: 2, backgroundColor: colors.accent },
  thumb: { position: 'absolute', width: 24, height: 24, marginLeft: -12, borderRadius: 12, backgroundColor: colors.accent },
  thumbDisabled: { opacity: 0.5 },
});
