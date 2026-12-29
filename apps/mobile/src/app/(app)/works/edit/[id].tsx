import { useLocalSearchParams, useRouter } from 'expo-router';
import type { ReactNode } from 'react';

import { useCurrentUser } from '@/features/auth/hooks/useAuthActions';
import { useDesignerProfile } from '@/features/designer/hooks/useDesignerProfile';
import { UploadForm } from '@/features/work/components/UploadForm';
import { useEditWork } from '@/features/work/hooks/useEditWork';
import { BackButton } from '@/ui/BackButton';
import { ScreenMessage } from '@/ui/ScreenMessage';

const failed = '無法載入作品，請返回後再試一次';

export default function EditWorkScreen() {
  const router = useRouter();
  const { id } = useLocalSearchParams<{ id: string }>();
  const { user, isLoading } = useCurrentUser();
  const back = () => (router.canGoBack() ? router.back() : router.replace('/'));
  const header = <BackButton onPress={back} />;

  // 儲存後要讓自己設計師頁的作品失效，所以要先知道自己的 id。
  if (!user) {
    return <ScreenMessage header={header} message={isLoading ? null : failed} />;
  }
  return <EditWork id={id} userId={user.id} header={header} onDone={back} />;
}

function EditWork({ id, userId, header, onDone }: { id: string; userId: string; header: ReactNode; onDone: () => void }) {
  // 服務清單來自自己的設計師頁；載入前表單不顯示關聯服務。
  const { profile } = useDesignerProfile(userId);
  const edit = useEditWork(id, userId);

  if (!edit.initial) {
    return <ScreenMessage header={header} message={edit.isLoading ? null : failed} />;
  }
  return (
    <UploadForm
      header={header}
      services={profile?.services ?? []}
      submitting={edit.saving}
      error={edit.error}
      initial={edit.initial}
      onSubmit={(fields) => {
        edit.save(fields).then(onDone, () => undefined); // 失敗時留在頁面顯示錯誤
      }}
    />
  );
}
