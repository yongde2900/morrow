import { useRouter } from 'expo-router';

import { NicknameForm } from '@/features/auth/components/NicknameForm';
import { useCurrentUser } from '@/features/auth/hooks/useAuthActions';
import { BackButton } from '@/ui/BackButton';
import { ScreenMessage } from '@/ui/ScreenMessage';

export default function NicknameScreen() {
  const router = useRouter();
  const { user, isLoading } = useCurrentUser();
  const goBack = () => (router.canGoBack() ? router.back() : router.replace('/settings'));
  const header = <BackButton onPress={goBack} />;

  if (!user) {
    return <ScreenMessage header={header} message={isLoading ? null : '無法載入暱稱，請返回後再試一次'} />;
  }
  return <NicknameForm header={header} initial={user.nickname} onSaved={goBack} />;
}
