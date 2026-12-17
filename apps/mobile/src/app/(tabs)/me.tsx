import { useFocusEffect, useRouter } from 'expo-router';
import { useBottomTabBarHeight } from 'expo-router/js-tabs';
import { Pressable, StyleSheet, Text, View } from 'react-native';

import { useCurrentUser, useSignOut } from '@/features/auth/hooks/useAuthActions';
import { DesignerEntry } from '@/features/designer/components/DesignerEntry';
import { useMyDesignerApplication } from '@/features/designer/hooks/useDesignerApplication';
import { colors, fonts } from '@/ui/theme';

// 暫時的「我的」：先放原本首頁的入口，#10 照畫布 06 做正式內容。
export default function MeScreen() {
  const { user, isLoading } = useCurrentUser();
  const signOut = useSignOut();
  const router = useRouter();
  const tabBarHeight = useBottomTabBarHeight();
  const { application, refetch } = useMyDesignerApplication();

  // 回到「我的」時重新取得：上次載入失敗，或申請剛被指令審核。
  useFocusEffect(refetch);

  return (
    <View style={[styles.container, { paddingBottom: tabBarHeight }]}>
      <Text style={styles.title}>Morrow</Text>
      <Text style={styles.text}>{isLoading ? '載入中…' : user ? `已登入：${user.email}` : ''}</Text>
      <DesignerEntry
        isDesigner={user?.isDesigner ?? false}
        application={application}
        onApply={() => router.push('/designer/apply')}
        onOpenStatus={() => router.push('/designer/application')}
        // /v1/me 還沒載入時不知道自己的 id，按了不做事。
        onOpenProfile={() => user && router.push(`/designers/${user.id}`)}
        onUpload={() => router.push('/works/new')}
      />
      <View style={styles.account}>
        <Pressable accessibilityRole="button" style={styles.button} onPress={signOut}>
          <Text style={styles.buttonText}>登出</Text>
        </Pressable>
        {/* 暫時的入口，做「我的」頁和設定頁時搬過去。 */}
        <Pressable accessibilityRole="button" style={styles.button} onPress={() => router.push('/account/delete')}>
          <Text style={styles.buttonText}>刪除帳號</Text>
        </Pressable>
      </View>
    </View>
  );
}

const styles = StyleSheet.create({
  container: { flex: 1, alignItems: 'center', justifyContent: 'center', gap: 16, backgroundColor: colors.ground },
  title: { fontFamily: fonts.brand, fontSize: 32, color: colors.ink },
  text: { fontFamily: fonts.regular, fontSize: 16, color: colors.muted },
  account: { flexDirection: 'row', gap: 12 },
  button: { borderWidth: 1, borderColor: colors.accent, borderRadius: 8, paddingVertical: 10, paddingHorizontal: 24 },
  buttonText: { fontFamily: fonts.regular, color: colors.ink, fontSize: 16 },
});
