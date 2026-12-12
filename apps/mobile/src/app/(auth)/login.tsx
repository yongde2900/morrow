import { Link, useRouter } from 'expo-router';
import { useEffect } from 'react';
import { Pressable, StyleSheet, Text } from 'react-native';

import { AuthForm } from '@/features/auth/components/AuthForm';
import { authErrorMessage } from '@/features/auth/errors';
import { useSignIn } from '@/features/auth/hooks/useAuthActions';
import { usePendingDeletion } from '@/features/auth/pendingDeletion';
import { Logo } from '@/ui/Logo';
import { colors, fonts } from '@/ui/theme';

export default function LoginScreen() {
  const signIn = useSignIn();
  const router = useRouter();
  const pendingDeletion = usePendingDeletion((s) => s.pending);
  // 帳號刪除中不是登入失敗：換到 M7，不顯示錯誤。回應缺欄位、pending 沒設上時照一般錯誤顯示。
  const failure = signIn.error?.code === 'ACCOUNT_PENDING_DELETION' && pendingDeletion ? null : signIn.error;

  // 用 replace：登入頁卸載，輸入過的密碼不會留著。
  useEffect(() => {
    if (pendingDeletion) {
      router.replace('/pending-deletion');
    }
  }, [pendingDeletion, router]);

  return (
    <AuthForm
      header={<Logo />}
      title="歡迎回來"
      subtitle="用 email 登入，繼續看你收藏的風格。"
      submitLabel="登入"
      pending={signIn.isPending}
      error={failure ? authErrorMessage(failure) : undefined}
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
