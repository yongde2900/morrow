import type { ReactNode } from 'react';
import { StyleSheet, Text, View } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';

import { colors, fonts } from './theme';

// ScreenMessage 是資料還沒好或載入失敗時的整頁畫面：返回鍵和一句話。message 是 null 時只留返回鍵。
export function ScreenMessage({ header, message }: { header: ReactNode; message: string | null }) {
  const insets = useSafeAreaInsets();
  return (
    <View style={[styles.screen, { paddingTop: insets.top + 16 }]}>
      {header}
      {message ? <Text style={styles.message}>{message}</Text> : null}
    </View>
  );
}

const styles = StyleSheet.create({
  screen: { flex: 1, paddingHorizontal: 24, alignItems: 'flex-start', backgroundColor: colors.ground },
  message: { alignSelf: 'stretch', marginTop: 32, textAlign: 'center', fontFamily: fonts.regular, fontSize: 16, lineHeight: 24, color: colors.muted },
});
