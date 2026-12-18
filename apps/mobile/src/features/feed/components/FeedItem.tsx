import { useEvent } from 'expo';
import { Image } from 'expo-image';
import { VideoView, type VideoPlayer } from 'expo-video';
import { useState, type ReactNode } from 'react';
import { Animated, Pressable, StyleSheet, Text, View } from 'react-native';

import type { Work } from '@/api/gen/models';
import { colors, fonts } from '@/ui/theme';

import { coverCachePolicy } from '../hooks/useCoverPrefetch';

type Props = {
  work: Work;
  height: number;
  player: VideoPlayer | null;
  isCurrent: boolean;
  onTogglePlay: () => void;
  overlay: ReactNode;
};

const fadeMs = 200;

// FeedItem 是影片流的一格：封面墊底，播放器有畫面後淡入，資訊疊在最上層。
export function FeedItem({ work, height, player, isCurrent, onTogglePlay, overlay }: Props) {
  return (
    <View style={[styles.cell, { height }]}>
      <Image source={work.coverUrl} style={StyleSheet.absoluteFill} contentFit="cover" cachePolicy={coverCachePolicy} testID="feed-cover" />
      {player ? <Video key={`${work.id}:${playerKey(player)}`} player={player} isCurrent={isCurrent} /> : null}
      <Pressable accessibilityRole="button" accessibilityLabel="播放或暫停" style={StyleSheet.absoluteFill} onPress={onTogglePlay} />
      {overlay}
    </View>
  );
}

// 每個播放器一個編號，當作 Video 的 key：換作品或換播放器都會重新掛載，
// opacity 回到 0（看到封面），上一個播放器留下的 error 狀態也不會跟過來。
const playerIds = new WeakMap<VideoPlayer, number>();
let nextPlayerId = 0;
const playerKey = (player: VideoPlayer) => {
  let id = playerIds.get(player);
  if (id === undefined) {
    id = nextPlayerId++;
    playerIds.set(player, id);
  }
  return id;
};

function Video({ player, isCurrent }: { player: VideoPlayer; isCurrent: boolean }) {
  const [opacity] = useState(() => new Animated.Value(0));
  const { status } = useEvent(player, 'statusChange', { status: player.status });
  const failed = status === 'error';

  const fadeIn = () => Animated.timing(opacity, { toValue: 1, duration: fadeMs, useNativeDriver: true }).start();

  return (
    <>
      {/* 失敗時回到封面。 */}
      <Animated.View testID="video" style={[StyleSheet.absoluteFill, { opacity: failed ? 0 : opacity }]}>
        <VideoView player={player} style={StyleSheet.absoluteFill} contentFit="cover" nativeControls={false} onFirstFrameRender={fadeIn} />
      </Animated.View>
      {isCurrent && failed ? <Text style={styles.error}>影片暫時無法播放</Text> : null}
    </>
  );
}

const styles = StyleSheet.create({
  cell: { overflow: 'hidden', backgroundColor: colors.ink },
  error: { position: 'absolute', alignSelf: 'center', top: '45%', fontFamily: fonts.medium, fontSize: 16, color: colors.onAccent },
});
