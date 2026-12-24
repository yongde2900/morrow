import { SymbolView } from 'expo-symbols';
import { Pressable, StyleSheet, Text, View } from 'react-native';

import type { User } from '@/api/gen/models';
import { colors, fonts } from '@/ui/theme';

import { joinedDays } from '../joinedDays';

type Props = { user: User | undefined; onOpenSettings: () => void; now?: Date };

// ProfileHeader 是「我的」頁（畫布 06）的頂部：標題、設定按鈕、頭像、暱稱和加入天數。
// 頭像圖片（#13）、城市、我的風格（#14）之後再加。
export function ProfileHeader({ user, onOpenSettings, now = new Date() }: Props) {
  return (
    <View style={styles.container}>
      <View style={styles.titleRow}>
        <Text accessibilityRole="header" style={styles.title}>
          我的
        </Text>
        <Pressable accessibilityRole="button" accessibilityLabel="設定" hitSlop={8} style={styles.settings} onPress={onOpenSettings}>
          <SymbolView
            name="gearshape"
            size={24}
            tintColor={colors.ink}
            accessible={false}
            accessibilityElementsHidden
            importantForAccessibility="no-hide-descendants"
          />
        </Pressable>
      </View>
      <View style={styles.profile}>
        <View style={styles.avatar}>
          {user ? <Text style={styles.initial}>{Array.from(user.nickname)[0]}</Text> : null}
        </View>
        {user ? (
          <View style={styles.names}>
            <Text style={styles.nickname} numberOfLines={1}>
              {user.nickname}
            </Text>
            <Text style={styles.meta}>{`加入 Morrow 第 ${joinedDays(user.createdAt, now)} 天`}</Text>
          </View>
        ) : null}
      </View>
    </View>
  );
}

const styles = StyleSheet.create({
  container: { paddingHorizontal: 24, gap: 20 },
  titleRow: { flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between' },
  title: { fontFamily: fonts.bold, fontSize: 28, lineHeight: 38, color: colors.ink },
  settings: { width: 44, height: 44, alignItems: 'center', justifyContent: 'center', marginRight: -10 },
  profile: { flexDirection: 'row', alignItems: 'center', gap: 16 },
  avatar: { width: 64, height: 64, borderRadius: 32, backgroundColor: colors.avatar, alignItems: 'center', justifyContent: 'center' },
  initial: { fontFamily: fonts.bold, fontSize: 26, color: colors.accent },
  names: { flex: 1, gap: 4 },
  nickname: { fontFamily: fonts.bold, fontSize: 20, lineHeight: 28, color: colors.ink },
  meta: { fontFamily: fonts.regular, fontSize: 13, lineHeight: 18, color: colors.muted },
});
