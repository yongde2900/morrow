import { useRouter } from 'expo-router';
import type { ReactNode } from 'react';

import { useCurrentUser } from '@/features/auth/hooks/useAuthActions';
import { ContactForm } from '@/features/designer/components/ContactForm';
import { useDesignerProfile } from '@/features/designer/hooks/useDesignerProfile';
import { BackButton } from '@/ui/BackButton';
import { ScreenMessage } from '@/ui/ScreenMessage';

const failedMessage = '無法載入聯繫方式，請返回後再試一次';

export default function ContactScreen() {
  const router = useRouter();
  const { user, isLoading } = useCurrentUser();
  const goBack = () => (router.canGoBack() ? router.back() : router.replace('/'));
  const header = <BackButton onPress={goBack} />;

  if (!user) {
    return <ScreenMessage header={header} message={isLoading ? null : failedMessage} />;
  }
  return <EditContact userId={user.id} header={header} onSaved={goBack} />;
}

// 目前的值來自自己的設計師頁。
function EditContact({ userId, header, onSaved }: { userId: string; header: ReactNode; onSaved: () => void }) {
  const { profile, isLoading } = useDesignerProfile(userId);

  // 表單只在掛載時讀 initial，所以要等資料載入後才顯示。
  if (!profile) {
    return <ScreenMessage header={header} message={isLoading ? null : failedMessage} />;
  }
  return <ContactForm header={header} initial={profile} onSaved={onSaved} />;
}
