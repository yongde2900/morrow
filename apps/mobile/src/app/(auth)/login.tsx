import { Link } from 'expo-router';
import { Text } from 'react-native';

import { AuthForm } from '@/features/auth/components/AuthForm';
import { authErrorMessage } from '@/features/auth/errors';
import { useSignIn } from '@/features/auth/hooks/useAuthActions';

export default function LoginScreen() {
  const signIn = useSignIn();
  return (
    <AuthForm
      title="登入 Morrow"
      submitLabel="登入"
      pending={signIn.isPending}
      error={signIn.error ? authErrorMessage(signIn.error) : undefined}
      onSubmit={(email, password) => signIn.mutate({ data: { email, password } })}
      footer={
        <Link href="/register">
          <Text>還沒有帳號？註冊</Text>
        </Link>
      }
    />
  );
}
