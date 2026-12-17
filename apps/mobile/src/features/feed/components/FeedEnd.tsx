import { ActivityIndicator, StyleSheet, Text, View } from 'react-native';

import { colors, fonts } from '@/ui/theme';

type Props = { height: number; variant: 'loading' | 'end' | 'empty' };

const messages = { end: '沒有更多影片了', empty: '還沒有影片，晚點再來看看' } as const;

// FeedEnd 是影片流最後一格（或沒有影片時唯一的一格）。
export function FeedEnd({ height, variant }: Props) {
  return (
    <View style={[styles.cell, { height }]}>
      {variant === 'loading' ? (
        <ActivityIndicator testID="feed-end-loading" color={colors.onAccent} />
      ) : (
        <Text style={styles.text}>{messages[variant]}</Text>
      )}
    </View>
  );
}

const styles = StyleSheet.create({
  cell: { alignItems: 'center', justifyContent: 'center', paddingHorizontal: 24, backgroundColor: colors.ink },
  text: { fontFamily: fonts.regular, fontSize: 16, lineHeight: 24, color: colors.onAccent },
});
