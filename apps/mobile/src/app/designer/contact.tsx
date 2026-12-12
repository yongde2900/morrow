import { useRouter } from 'expo-router';
import type { ReactNode } from 'react';
import { StyleSheet, Text, View } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';

import { useCurrentUser } from '@/features/auth/hooks/useAuthActions';
import { ContactForm } from '@/features/designer/components/ContactForm';
import { useDesignerProfile } from '@/features/designer/hooks/useDesignerProfile';
import { BackButton } from '@/ui/BackButton';
import { colors, fonts } from '@/ui/theme';

export default function ContactScreen() {
  const router = useRouter();
  const { user, isLoading } = useCurrentUser();
  const goBack = () => (router.canGoBack() ? router.back() : router.replace('/'));
  const header = <BackButton onPress={goBack} />;

  if (!user) {
    return <Placeholder header={header} failed={!isLoading} />;
  }
  return <EditContact userId={user.id} header={header} onSaved={goBack} />;
}

// 目前的值來自自己的設計師頁。
function EditContact({ userId, header, onSaved }: { userId: string; header: ReactNode; onSaved: () => void }) {
  const { profile, isLoading } = useDesignerProfile(userId);

  // 表單只在掛載時讀 initial，所以要等資料載入後才顯示。
  if (!profile) {
    return <Placeholder header={header} failed={!isLoading} />;
  }
  return <ContactForm header={header} initial={profile} onSaved={onSaved} />;
}

function Placeholder({ header, failed }: { header: ReactNode; failed: boolean }) {
  const insets = useSafeAreaInsets();
  return (
    <View style={[styles.screen, { paddingTop: insets.top + 16 }]}>
      {header}
      {failed ? <Text style={styles.message}>無法載入聯繫方式，請返回後再試一次</Text> : null}
    </View>
  );
}

const styles = StyleSheet.create({
  screen: { flex: 1, paddingHorizontal: 24, alignItems: 'flex-start', backgroundColor: colors.ground },
  message: { alignSelf: 'stretch', marginTop: 32, textAlign: 'center', fontFamily: fonts.regular, fontSize: 16, lineHeight: 24, color: colors.muted },
});
