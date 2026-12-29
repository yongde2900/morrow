import { useRouter } from 'expo-router';
import { useEffect } from 'react';

import { ApplicationForm } from '@/features/designer/components/ApplicationForm';
import { ApplicationPlaceholder } from '@/features/designer/components/ApplicationPlaceholder';
import { designerErrorMessage } from '@/features/designer/errors';
import { useMyDesignerApplication, useSubmitDesignerApplication } from '@/features/designer/hooks/useDesignerApplication';
import { BackButton } from '@/ui/BackButton';

export default function ApplyScreen() {
  const router = useRouter();
  const { application, isLoading } = useMyDesignerApplication();
  const submit = useSubmitDesignerApplication();

  // 送出成功、或直接打開網址但已經在審核中／已核准：換成狀態頁，不能返回表單。
  const done = submit.isSuccess || application?.status === 'pending' || application?.status === 'approved';
  useEffect(() => {
    if (done) {
      router.replace('/designer/application');
    }
  }, [done, router]);

  const header = <BackButton onPress={() => (router.canGoBack() ? router.back() : router.replace('/'))} />;

  // 表單只在掛載時讀 initial，所以要等最近一筆申請載入後才顯示。
  if (done || application === undefined) {
    return <ApplicationPlaceholder header={header} failed={!done && !isLoading} />;
  }

  return (
    <ApplicationForm
      header={header}
      initial={application?.status === 'rejected' ? application : undefined}
      pending={submit.isPending}
      error={submit.error ? designerErrorMessage(submit.error) : undefined}
      onSubmit={(data) => submit.mutate({ data })}
    />
  );
}
