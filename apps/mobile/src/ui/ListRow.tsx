import { Pressable, StyleSheet, Text, View } from 'react-native';

import { colors, fonts } from './theme';

type Props = { label: string; value?: string; onPress?: () => void; destructive?: boolean };

// ListRow 是設定頁、「我的」頁的一列：左邊標籤，右邊值；能點時右邊有箭頭。
export function ListRow({ label, value, onPress, destructive }: Props) {
  const content = (
    <>
      <Text style={[styles.label, destructive && styles.destructive]}>{label}</Text>
      <View style={styles.trailing}>
        {value ? (
          <Text style={styles.value} numberOfLines={1}>
            {value}
          </Text>
        ) : null}
        {onPress ? (
          <Text
            style={styles.chevron}
            accessible={false}
            accessibilityElementsHidden
            importantForAccessibility="no-hide-descendants"
          >
            ›
          </Text>
        ) : null}
      </View>
    </>
  );
  if (!onPress) {
    return <View style={styles.row}>{content}</View>;
  }
  return (
    <Pressable accessibilityRole="button" style={({ pressed }) => [styles.row, pressed && styles.pressed]} onPress={onPress}>
      {content}
    </Pressable>
  );
}

const styles = StyleSheet.create({
  row: {
    minHeight: 52,
    paddingHorizontal: 16,
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: 12,
    backgroundColor: colors.surface,
  },
  pressed: { backgroundColor: colors.chip },
  label: { fontFamily: fonts.regular, fontSize: 16, color: colors.ink },
  destructive: { color: colors.error },
  trailing: { flexDirection: 'row', alignItems: 'center', gap: 8, flexShrink: 1 },
  value: { fontFamily: fonts.regular, fontSize: 15, color: colors.muted, flexShrink: 1 },
  chevron: { fontFamily: fonts.regular, fontSize: 20, color: colors.muted },
});
