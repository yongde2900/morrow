import { useRouter } from 'expo-router';

import { DeleteAccountForm } from '@/features/auth/components/DeleteAccountForm';
import { BackButton } from '@/ui/BackButton';

export default function DeleteAccountScreen() {
  const router = useRouter();
  const goBack = () => (router.canGoBack() ? router.back() : router.replace('/'));

  // onDeleted 不導頁：清掉 token 後保護路由會切到登入頁，再導一次會跳兩次。
  return <DeleteAccountForm header={<BackButton onPress={goBack} />} onDeleted={() => {}} onCancel={goBack} />;
}
