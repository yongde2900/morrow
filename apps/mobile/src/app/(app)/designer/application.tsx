import { useFocusEffect, useRouter } from 'expo-router';
import { useCallback, useEffect } from 'react';

import { useCurrentUser } from '@/features/auth/hooks/useAuthActions';
import { ApplicationPlaceholder } from '@/features/designer/components/ApplicationPlaceholder';
import { ApplicationStatus } from '@/features/designer/components/ApplicationStatus';
import { useMyDesignerApplication } from '@/features/designer/hooks/useDesignerApplication';
import { BackButton } from '@/ui/BackButton';

export default function ApplicationScreen() {
  const router = useRouter();
  const { application, isLoading, refetch } = useMyDesignerApplication();
  const { refetch: refetchUser } = useCurrentUser();

  // 回到頁面時重新取得，指令核准或駁回後看得到新狀態，「我的」頁的入口也同步。
  useFocusEffect(
    useCallback(() => {
      refetch();
      refetchUser();
    }, [refetch, refetchUser]),
  );

  const neverApplied = application === null;
  useEffect(() => {
    if (neverApplied) {
      router.replace('/designer/apply');
    }
  }, [neverApplied, router]);

  const header = <BackButton onPress={() => (router.canGoBack() ? router.back() : router.replace('/'))} />;

  if (!application) {
    return <ApplicationPlaceholder header={header} failed={application === undefined && !isLoading} />;
  }

  return <ApplicationStatus header={header} application={application} onReapply={() => router.replace('/designer/apply')} />;
}
