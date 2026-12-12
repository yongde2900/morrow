import { useEffect } from 'react';
import { AccessibilityInfo, ActivityIndicator, ScrollView, StyleSheet, Text, View } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';

import { Logo } from '@/ui/Logo';
import { colors, fonts } from '@/ui/theme';

const title = '暫時無法連線到 Morrow';

// ServiceUnavailableScreen 是畫布 M8：API 無法使用時的畫面，恢復後自動離開，所以沒有按鈕。
export function ServiceUnavailableScreen() {
  const insets = useSafeAreaInsets();

  // M8 是疊上去的，焦點不會自己移過來，所以主動唸出標題。
  useEffect(() => {
    AccessibilityInfo.announceForAccessibility(title);
  }, []);

  return (
    <View style={[styles.screen, { paddingTop: insets.top, paddingBottom: insets.bottom }]}>
      <ScrollView style={styles.fill} contentContainerStyle={styles.content} alwaysBounceVertical={false}>
        <View style={styles.header}>
          <Logo />
        </View>
        <Text style={styles.title} accessibilityRole="header">
          {title}
        </Text>
        <Text style={styles.description}>請確認網路連線，或稍後再試。連線恢復後，會自動回到剛才的畫面。</Text>
        <View style={styles.card}>
          <ActivityIndicator size="small" color={colors.accent} />
          <Text style={styles.cardText}>正在重新連線…</Text>
        </View>
      </ScrollView>
    </View>
  );
}

const styles = StyleSheet.create({
  screen: { flex: 1, backgroundColor: colors.ground },
  fill: { flex: 1 },
  content: { paddingTop: 72, paddingHorizontal: 24, paddingBottom: 16 },
  header: { alignItems: 'flex-start' },
  title: { fontFamily: fonts.bold, fontSize: 28, lineHeight: 38, color: colors.ink, marginTop: 40 },
  description: { fontFamily: fonts.regular, fontSize: 15, lineHeight: 22, color: colors.muted, marginTop: 8 },
  card: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 12,
    marginTop: 24,
    padding: 16,
    borderRadius: 16,
    borderWidth: 1,
    borderColor: colors.border,
    backgroundColor: colors.surface,
  },
  cardText: { flexShrink: 1, fontFamily: fonts.regular, fontSize: 14, lineHeight: 22, color: colors.ink },
});
