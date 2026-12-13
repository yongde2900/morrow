import { useLocalSearchParams, useRouter } from 'expo-router';

import { useCurrentUser } from '@/features/auth/hooks/useAuthActions';
import { DesignerProfile } from '@/features/designer/components/DesignerProfile';
import { useDesignerProfile } from '@/features/designer/hooks/useDesignerProfile';
import { BackButton } from '@/ui/BackButton';
import { ScreenMessage } from '@/ui/ScreenMessage';

export default function DesignerScreen() {
  const router = useRouter();
  const { id } = useLocalSearchParams<{ id: string }>();
  const { user } = useCurrentUser();
  const { profile, notFound, isLoading } = useDesignerProfile(id);

  const header = <BackButton onPress={() => (router.canGoBack() ? router.back() : router.replace('/'))} />;

  // notFound 先判斷：重新取得回 404 時，快取裡可能還有舊資料。
  if (notFound || !profile) {
    const message = notFound ? '找不到這位設計師' : isLoading ? null : '無法載入設計師頁，請返回後再試一次';
    return <ScreenMessage header={header} message={message} />;
  }

  return (
    <DesignerProfile
      header={header}
      profile={profile}
      isOwner={user?.id === id}
      onEditContact={() => router.push('/designer/contact')}
      onManageServices={() => router.push('/designer/services')}
    />
  );
}
