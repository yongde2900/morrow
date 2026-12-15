import Slider from '@react-native-community/slider';
import { getThumbnailAsync } from 'expo-video-thumbnails';
import { useEffect, useRef, useState } from 'react';
import { Image, StyleSheet, Text, View } from 'react-native';

import { colors, fonts } from '@/ui/theme';

import type { PickedVideo } from '../pickVideo';

type Props = { video: PickedVideo; disabled?: boolean; onChange: (coverTimeMs: number) => void };

// 預設封面是第 1 秒；影片不到 1 秒時用 0。
export const defaultCoverTimeMs = (durationMs: number) => (durationMs < 1000 ? 0 : 1000);

const formatTime = (ms: number) => `${Math.floor(ms / 60_000)}:${String(Math.floor(ms / 1000) % 60).padStart(2, '0')}`;

// CoverPicker 是封面預覽和選秒數的滑桿，只在放開時產生那一秒的畫面。
export function CoverPicker({ video, disabled, onChange }: Props) {
  const [timeMs, setTimeMs] = useState(defaultCoverTimeMs(video.durationMs));
  const [frame, setFrame] = useState<string>();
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

  const commit = (ms: number) => {
    setTimeMs(ms);
    onChange(ms);
    show(ms);
  };

  return (
    <View style={styles.container}>
      <View style={styles.preview}>
        {frame ? <Image testID="cover-preview" source={{ uri: frame }} style={styles.image} /> : null}
      </View>
      <Text style={styles.time}>
        封面 {formatTime(timeMs)} / {formatTime(video.durationMs)}
      </Text>
      <Slider
        testID="cover-slider"
        accessibilityLabel="封面時間"
        style={styles.slider}
        minimumValue={0}
        maximumValue={video.durationMs}
        value={timeMs}
        disabled={disabled}
        minimumTrackTintColor={colors.accent}
        maximumTrackTintColor={colors.border}
        thumbTintColor={colors.accent}
        onValueChange={(value) => setTimeMs(Math.round(value))}
        onSlidingComplete={(value) => commit(Math.round(value))}
      />
    </View>
  );
}

const styles = StyleSheet.create({
  container: { gap: 8 },
  preview: { width: 120, aspectRatio: 9 / 16, borderRadius: 12, overflow: 'hidden', backgroundColor: colors.divider },
  image: { width: '100%', height: '100%' },
  time: { fontFamily: fonts.regular, fontSize: 13, color: colors.muted },
  slider: { height: 44 },
});
