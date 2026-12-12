import { Redirect } from 'expo-router';

import { PendingDeletionNotice } from '@/features/auth/components/PendingDeletionNotice';
import { usePendingDeletion } from '@/features/auth/pendingDeletion';

export default function PendingDeletionScreen() {
  const pending = usePendingDeletion((s) => s.pending);

  // 沒有取消憑證（直接開到這頁、或按了「維持刪除」）就回登入頁。
  if (!pending) {
    return <Redirect href="/login" />;
  }

  // 取消成功後保護路由會切到首頁；「維持刪除」清掉 pending 後由上面導回。兩個 callback 都不用導頁。
  return <PendingDeletionNotice scheduledAt={pending.scheduledAt} onCancelled={() => {}} onKeep={() => {}} />;
}
