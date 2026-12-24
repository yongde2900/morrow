import { useFocusEffect, useRouter } from 'expo-router';
import { useBottomTabBarHeight } from 'expo-router/js-tabs';
import { ScrollView, StyleSheet, View } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';

import { ProfileHeader } from '@/features/auth/components/ProfileHeader';
import { useCurrentUser } from '@/features/auth/hooks/useAuthActions';
import { DesignerEntry } from '@/features/designer/components/DesignerEntry';
import { useMyDesignerApplication } from '@/features/designer/hooks/useDesignerApplication';
import { colors } from '@/ui/theme';

export default function MeScreen() {
  const { user } = useCurrentUser();
  const router = useRouter();
  const insets = useSafeAreaInsets();
  const tabBarHeight = useBottomTabBarHeight();
  const { application, refetch } = useMyDesignerApplication();

  // 回到「我的」時重新取得：上次載入失敗，或申請剛被指令審核。
  useFocusEffect(refetch);

  return (
    <View style={styles.screen}>
      <ScrollView contentContainerStyle={[styles.content, { paddingTop: insets.top + 8, paddingBottom: tabBarHeight + 24 }]}>
        <ProfileHeader user={user} onOpenSettings={() => router.push('/settings')} />
        <DesignerEntry
          isDesigner={user?.isDesigner ?? false}
          application={application}
          onApply={() => router.push('/designer/apply')}
          onOpenStatus={() => router.push('/designer/application')}
          // /v1/me 還沒載入時不知道自己的 id，按了不做事。
          onOpenProfile={() => user && router.push(`/designers/${user.id}`)}
          onUpload={() => router.push('/works/new')}
        />
      </ScrollView>
    </View>
  );
}

const styles = StyleSheet.create({
  screen: { flex: 1, backgroundColor: colors.ground },
  content: { gap: 24 },
});
