import type { ReactNode } from 'react';
import { StyleSheet, Text, View } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';

import { colors, fonts } from '@/ui/theme';

// ApplicationPlaceholder 在申請資料還沒到手時佔住畫面，讓使用者仍然能返回。
export function ApplicationPlaceholder({ header, failed }: { header?: ReactNode; failed: boolean }) {
  const insets = useSafeAreaInsets();

  return (
    <View style={[styles.screen, { paddingTop: insets.top + 16 }]}>
      <View style={styles.header}>{header}</View>
      {failed ? <Text style={styles.text}>無法載入申請資料，請返回後再試一次</Text> : null}
    </View>
  );
}

const styles = StyleSheet.create({
  screen: { flex: 1, paddingHorizontal: 24, gap: 12, backgroundColor: colors.ground },
  header: { alignItems: 'flex-start' },
  text: { fontFamily: fonts.regular, fontSize: 14, lineHeight: 22, color: colors.muted },
});
