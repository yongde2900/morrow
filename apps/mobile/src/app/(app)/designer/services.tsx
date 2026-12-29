import { useRouter } from 'expo-router';
import type { ReactNode } from 'react';

import { useCurrentUser } from '@/features/auth/hooks/useAuthActions';
import { ServiceList } from '@/features/designer/components/ServiceList';
import { useDesignerProfile } from '@/features/designer/hooks/useDesignerProfile';
import { BackButton } from '@/ui/BackButton';
import { ScreenMessage } from '@/ui/ScreenMessage';

const failedMessage = '無法載入服務項目，請返回後再試一次';

export default function ServicesScreen() {
  const router = useRouter();
  const { user, isLoading } = useCurrentUser();
  const header = <BackButton onPress={() => (router.canGoBack() ? router.back() : router.replace('/'))} />;

  if (!user) {
    return <ScreenMessage header={header} message={isLoading ? null : failedMessage} />;
  }
  return <MyServices userId={user.id} header={header} />;
}

// 清單來自自己的設計師頁。
function MyServices({ userId, header }: { userId: string; header: ReactNode }) {
  const { profile, isLoading } = useDesignerProfile(userId);

  if (!profile) {
    return <ScreenMessage header={header} message={isLoading ? null : failedMessage} />;
  }
  return <ServiceList header={header} services={profile.services} />;
}
