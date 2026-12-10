import { Pressable, StyleSheet, Text, View } from 'react-native';

import { useCurrentUser, useSignOut } from '@/features/auth/hooks/useAuthActions';
import { colors, fonts } from '@/ui/theme';

// 暫時的首頁：確認登入狀態，等 2.2 短影音流再替換。
export default function HomeScreen() {
  const { user, isLoading } = useCurrentUser();
  const signOut = useSignOut();

  return (
    <View style={styles.container}>
      <Text style={styles.title}>Morrow</Text>
      <Text style={styles.text}>{isLoading ? '載入中…' : user ? `已登入：${user.email}` : ''}</Text>
      <Pressable accessibilityRole="button" style={styles.button} onPress={signOut}>
        <Text style={styles.buttonText}>登出</Text>
      </Pressable>
    </View>
  );
}

const styles = StyleSheet.create({
  container: { flex: 1, alignItems: 'center', justifyContent: 'center', gap: 16, backgroundColor: colors.ground },
  title: { fontFamily: fonts.brand, fontSize: 32, color: colors.ink },
  text: { fontFamily: fonts.regular, fontSize: 16, color: colors.muted },
  button: { borderWidth: 1, borderColor: colors.accent, borderRadius: 8, paddingVertical: 10, paddingHorizontal: 24 },
  buttonText: { fontFamily: fonts.regular, color: colors.ink, fontSize: 16 },
});
