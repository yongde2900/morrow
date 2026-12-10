import { Link } from 'expo-router';
import { Text } from 'react-native';

import { AuthForm } from '@/features/auth/components/AuthForm';
import { authErrorMessage } from '@/features/auth/errors';
import { useSignUp } from '@/features/auth/hooks/useAuthActions';

export default function RegisterScreen() {
  const signUp = useSignUp();
  return (
    <AuthForm
      title="建立帳號"
      submitLabel="註冊"
      passwordAutoComplete="new-password"
      pending={signUp.isPending}
      error={signUp.error ? authErrorMessage(signUp.error) : undefined}
      onSubmit={(email, password) => signUp.mutate({ data: { email, password } })}
      footer={
        <Link href="/login">
          <Text>已經有帳號？登入</Text>
        </Link>
      }
    />
  );
}
