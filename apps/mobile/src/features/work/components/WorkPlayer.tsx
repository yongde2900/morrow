import { useVideoPlayer, VideoView } from 'expo-video';
import { useEffect, useState, type ReactNode } from 'react';
import { AppState, Pressable, StyleSheet, View } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';

import type { Work } from '@/api/gen/models';
import { colors } from '@/ui/theme';

import { WorkInfo } from './WorkInfo';

type Props = {
  work: Work;
  active: boolean; // 這個頁面在最上層；被別的頁面蓋住時暫停
  header: ReactNode; // 左上角：頁面放返回鍵
  onOpenDesigner: () => void;
};

// WorkPlayer 是作品播放頁：全螢幕直式播放，資訊疊在下方。
export function WorkPlayer({ work, active, header, onOpenDesigner }: Props) {
  const insets = useSafeAreaInsets();
  const [expanded, setExpanded] = useState(false);
  const player = useVideoPlayer(work.playbackUrl ?? null, (p) => {
    p.loop = true;
    p.play();
  });

  // 使用者點一下暫停只屬於這次播放：被蓋住再回來時不會自己又播。
  const [userPaused, setUserPaused] = useState(false);
  const [appActive, setAppActive] = useState(AppState.currentState === 'active');

  useEffect(() => {
    const subscription = AppState.addEventListener('change', (state) => setAppActive(state === 'active'));
    return () => subscription.remove();
  }, []);

  const playing = active && appActive && !userPaused;
  useEffect(() => {
    if (playing) player.play();
    else player.pause();
  }, [player, playing]);

  const toggle = () => setUserPaused((value) => !value);

  return (
    <View style={styles.screen}>
      <Pressable accessibilityLabel="播放或暫停" style={StyleSheet.absoluteFill} onPress={toggle}>
        <VideoView player={player} style={StyleSheet.absoluteFill} contentFit="cover" nativeControls={false} />
      </Pressable>
      <View pointerEvents="box-none" style={[styles.header, { top: insets.top + 8 }]}>
        <View style={styles.back}>{header}</View>
      </View>
      <WorkInfo
        work={work}
        expanded={expanded}
        onToggleExpanded={() => setExpanded((value) => !value)}
        onOpenDesigner={onOpenDesigner}
        onContact={onOpenDesigner}
        bottomInset={insets.bottom + 8}
      />
    </View>
  );
}

const styles = StyleSheet.create({
  screen: { flex: 1, backgroundColor: colors.ink },
  header: { position: 'absolute', left: 24 },
  back: { backgroundColor: colors.surface, borderRadius: 22, paddingLeft: 10 },
});
