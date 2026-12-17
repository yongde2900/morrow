import { useVideoPlayer, VideoView } from 'expo-video';
import type { ReactNode } from 'react';
import { Pressable, StyleSheet, Text, View } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';

import type { Work } from '@/api/gen/models';
import { colors, fonts } from '@/ui/theme';

import { formatWorkPrice } from '../format';

type Props = {
  work: Work;
  header: ReactNode; // 左上角：頁面放返回鍵
  onOpenDesigner: () => void;
};

// WorkPlayer 是作品播放頁：全螢幕直式播放，資訊疊在下方。
export function WorkPlayer({ work, header, onOpenDesigner }: Props) {
  const insets = useSafeAreaInsets();
  const player = useVideoPlayer(work.playbackUrl ?? null, (p) => {
    p.loop = true;
    p.play();
  });

  const toggle = () => (player.playing ? player.pause() : player.play());

  return (
    <View style={styles.screen}>
      <Pressable accessibilityLabel="播放或暫停" style={StyleSheet.absoluteFill} onPress={toggle}>
        <VideoView player={player} style={StyleSheet.absoluteFill} contentFit="cover" nativeControls={false} />
      </Pressable>
      <View pointerEvents="box-none" style={[styles.header, { top: insets.top + 8 }]}>
        <View style={styles.back}>{header}</View>
      </View>
      <View pointerEvents="box-none" style={[styles.info, { paddingBottom: insets.bottom + 24 }]}>
        <Pressable accessibilityRole="button" accessibilityLabel={work.designer.displayName} onPress={onOpenDesigner}>
          <Text style={styles.designer}>{work.designer.displayName}</Text>
        </Pressable>
        {work.description ? <Text style={styles.text}>{work.description}</Text> : null}
        {work.tags.length > 0 ? (
          <Text style={styles.tags}>{work.tags.map((tag) => `#${tag.name}`).join(' ')}</Text>
        ) : null}
        {work.service ? (
          <View style={styles.service}>
            <Text style={styles.serviceName}>{work.service.name}</Text>
            <Text style={styles.servicePrice}>{formatWorkPrice(work.service.price, work.service.priceIsStarting)}</Text>
          </View>
        ) : null}
      </View>
    </View>
  );
}

const styles = StyleSheet.create({
  screen: { flex: 1, backgroundColor: colors.ink },
  header: { position: 'absolute', left: 24 },
  back: { backgroundColor: colors.surface, borderRadius: 22, paddingLeft: 10 },
  info: { position: 'absolute', left: 0, right: 0, bottom: 0, paddingHorizontal: 24, paddingTop: 48, gap: 8 },
  designer: { fontFamily: fonts.bold, fontSize: 18, lineHeight: 26, color: colors.onAccent },
  text: { fontFamily: fonts.regular, fontSize: 15, lineHeight: 22, color: colors.onAccent },
  tags: { fontFamily: fonts.medium, fontSize: 14, lineHeight: 20, color: colors.onAccent },
  service: { flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between', alignSelf: 'stretch', marginTop: 4, padding: 12, borderRadius: 12, backgroundColor: colors.surface },
  serviceName: { fontFamily: fonts.medium, fontSize: 15, color: colors.ink },
  servicePrice: { fontFamily: fonts.bold, fontSize: 15, color: colors.accent },
});
