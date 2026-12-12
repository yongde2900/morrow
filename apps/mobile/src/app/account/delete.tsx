import { useRouter } from 'expo-router';

import { DeleteAccountForm } from '@/features/auth/components/DeleteAccountForm';
import { BackButton } from '@/ui/BackButton';

export default function DeleteAccountScreen() {
  const router = useRouter();
  const goBack = () => (router.canGoBack() ? router.back() : router.replace('/'));

  // 刪除成功後不用導頁：清掉 token 後保護路由會切到登入頁，再導一次會跳兩次。
  return <DeleteAccountForm header={<BackButton onPress={goBack} />} onCancel={goBack} />;
}
