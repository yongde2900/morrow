import { useRouter } from 'expo-router';
import { Pressable, StyleSheet, Text, View } from 'react-native';

import { AuthForm } from '@/features/auth/components/AuthForm';
import { authErrorMessage } from '@/features/auth/errors';
import { useSignUp } from '@/features/auth/hooks/useAuthActions';
import { colors, fonts } from '@/ui/theme';

export default function RegisterScreen() {
  const signUp = useSignUp();
  const router = useRouter();

  // 直接開到註冊頁時沒有上一頁，改成換到登入頁。
  const goBack = () => (router.canGoBack() ? router.back() : router.replace('/login'));

  return (
    <AuthForm
      header={
        <Pressable accessibilityRole="button" accessibilityLabel="返回登入" style={styles.back} onPress={goBack}>
          <View style={styles.chevron} />
        </Pressable>
      }
      title="建立帳號"
      subtitle="註冊後就能按讚、收藏風格、追蹤喜歡的設計師。"
      passwordHint="8 到 128 個字元"
      passwordAutoComplete="new-password"
      submitLabel="註冊"
      pending={signUp.isPending}
      error={signUp.error ? authErrorMessage(signUp.error) : undefined}
      withNickname
      onSubmit={(email, password, nickname) => signUp.mutate({ data: { email, password, nickname } })}
      footer={
        // 回到 stack 裡原本的登入頁，不要再疊一個。
        <Pressable accessibilityRole="link" style={styles.link} onPress={() => router.dismissTo('/login')}>
          <Text style={styles.linkText}>已經有帳號？登入</Text>
        </Pressable>
      }
    />
  );
}

const styles = StyleSheet.create({
  back: { width: 44, height: 44, marginLeft: -10, alignItems: 'center', justifyContent: 'center' },
  chevron: { width: 12, height: 12, borderLeftWidth: 2, borderBottomWidth: 2, borderColor: colors.ink, transform: [{ rotate: '45deg' }] },
  link: { height: 44, alignItems: 'center', justifyContent: 'center' },
  linkText: { fontFamily: fonts.regular, fontSize: 14, color: colors.muted },
});
