import { useNavigation, usePreventRemove, useRouter } from 'expo-router';
import { useEffect, useRef, type ReactNode } from 'react';
import { Alert } from 'react-native';

import { useCurrentUser } from '@/features/auth/hooks/useAuthActions';
import { useDesignerProfile } from '@/features/designer/hooks/useDesignerProfile';
import { UploadForm } from '@/features/work/components/UploadForm';
import { UploadProgress } from '@/features/work/components/UploadProgress';
import { useUploadWork } from '@/features/work/hooks/useUploadWork';
import { BackButton } from '@/ui/BackButton';
import { ScreenMessage } from '@/ui/ScreenMessage';

export default function NewWorkScreen() {
  const router = useRouter();
  const { user, isLoading } = useCurrentUser();
  const header = <BackButton onPress={() => (router.canGoBack() ? router.back() : router.replace('/'))} />;

  // 傳完要回到自己的設計師頁，所以要先知道自己的 id。
  if (!user) {
    return <ScreenMessage header={header} message={isLoading ? null : '無法載入上傳畫面，請返回後再試一次'} />;
  }
  return <NewWork userId={user.id} header={header} />;
}

function NewWork({ userId, header }: { userId: string; header: ReactNode }) {
  const router = useRouter();
  const navigation = useNavigation();
  // 服務清單來自自己的設計師頁；載入前表單不顯示關聯服務。
  const { profile } = useDesignerProfile(userId);
  const upload = useUploadWork();
  const unfinished = upload.state === 'creating' || upload.state === 'uploading' || upload.canRetry;
  const done = upload.state === 'done';
  const finished = useRef(false);

  // 返回鍵和滑動返回都會經過這裡。
  usePreventRemove(unfinished, ({ data }) => {
    Alert.alert('離開會取消上傳', undefined, [
      { text: '繼續上傳', style: 'cancel' },
      {
        text: '確定',
        style: 'destructive',
        onPress: () => {
          // 對話框開著時已經傳完並離開了：不能再執行原本的返回。
          if (!finished.current) {
            void upload.cancel();
            navigation.dispatch(data.action);
          }
        },
      },
    ]);
  });

  useEffect(() => {
    if (done) {
      finished.current = true;
      // 從設計師頁進來時回到原本那一頁，不疊第二個。
      router.dismissTo(`/designers/${userId}`);
    }
  }, [done, router, userId]);

  const showProgress = unfinished || done;

  return (
    <UploadForm
      header={header}
      services={profile?.services ?? []}
      submitting={showProgress}
      error={upload.error}
      progress={
        showProgress ? <UploadProgress progress={upload.progress} error={upload.error} onRetry={upload.retry} /> : undefined
      }
      onSubmit={upload.submit}
    />
  );
}
