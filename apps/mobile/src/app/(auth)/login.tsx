import { Link } from 'expo-router';
import { Pressable, StyleSheet, Text } from 'react-native';

import { AuthForm } from '@/features/auth/components/AuthForm';
import { authErrorMessage } from '@/features/auth/errors';
import { useSignIn } from '@/features/auth/hooks/useAuthActions';
import { Logo } from '@/ui/Logo';
import { colors, fonts } from '@/ui/theme';

export default function LoginScreen() {
  const signIn = useSignIn();
  return (
    <AuthForm
      header={<Logo />}
      title="歡迎回來"
      subtitle="用 email 登入，繼續看你收藏的風格。"
      submitLabel="登入"
      pending={signIn.isPending}
      error={signIn.error ? authErrorMessage(signIn.error) : undefined}
      onSubmit={(email, password) => signIn.mutate({ data: { email, password } })}
      footer={
        <Link href="/register" asChild>
          <Pressable style={styles.link}>
            <Text style={styles.linkText}>還沒有帳號？註冊</Text>
          </Pressable>
        </Link>
      }
    />
  );
}

const styles = StyleSheet.create({
  link: { height: 44, alignItems: 'center', justifyContent: 'center' },
  linkText: { fontFamily: fonts.regular, fontSize: 14, color: colors.muted },
});
