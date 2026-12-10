import { StyleSheet, Text, View } from 'react-native';

import { colors, fonts } from './theme';

// 畫布的 logo：半圓在上、圓角橫線在下，右邊接品牌字樣。
export function Logo() {
  return (
    <View accessible accessibilityRole="header" accessibilityLabel="Morrow" style={styles.container}>
      <View style={styles.mark}>
        <View style={styles.sun} />
        <View style={styles.horizon} />
      </View>
      <Text style={styles.wordmark}>Morrow</Text>
    </View>
  );
}

const styles = StyleSheet.create({
  container: { flexDirection: 'row', alignItems: 'center', gap: 10 },
  mark: { gap: 3 },
  sun: { width: 32, height: 16, borderTopLeftRadius: 16, borderTopRightRadius: 16, backgroundColor: colors.accent },
  horizon: { width: 32, height: 1.8, borderRadius: 0.9, backgroundColor: colors.ink },
  wordmark: { fontFamily: fonts.brand, fontSize: 32, lineHeight: 40, letterSpacing: 0.5, color: colors.ink },
});
