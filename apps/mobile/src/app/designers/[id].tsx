import { useLocalSearchParams, useRouter } from 'expo-router';
import { StyleSheet, Text, View } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';

import { useCurrentUser } from '@/features/auth/hooks/useAuthActions';
import { DesignerProfile } from '@/features/designer/components/DesignerProfile';
import { useDesignerProfile } from '@/features/designer/hooks/useDesignerProfile';
import { BackButton } from '@/ui/BackButton';
import { colors, fonts } from '@/ui/theme';

export default function DesignerScreen() {
  const router = useRouter();
  const insets = useSafeAreaInsets();
  const { id } = useLocalSearchParams<{ id: string }>();
  const { user } = useCurrentUser();
  const { profile, notFound, isLoading } = useDesignerProfile(id);

  const header = <BackButton onPress={() => (router.canGoBack() ? router.back() : router.replace('/'))} />;

  // notFound 先判斷：重新取得回 404 時，快取裡可能還有舊資料。
  if (notFound || !profile) {
    const message = notFound ? '找不到這位設計師' : isLoading ? null : '無法載入設計師頁，請返回後再試一次';
    return (
      <View style={[styles.screen, { paddingTop: insets.top }]}>
        {header}
        {message ? <Text style={styles.message}>{message}</Text> : null}
      </View>
    );
  }

  return (
    <DesignerProfile
      header={header}
      profile={profile}
      isOwner={user?.id === id}
      onEditContact={() => router.push('/designer/contact')}
      onManageServices={() => router.push('/designer/services')}
    />
  );
}

const styles = StyleSheet.create({
  screen: { flex: 1, paddingHorizontal: 24, alignItems: 'flex-start', backgroundColor: colors.ground },
  message: { alignSelf: 'stretch', marginTop: 32, textAlign: 'center', fontFamily: fonts.regular, fontSize: 16, lineHeight: 24, color: colors.muted },
});
