import { useIsFocused, useLocalSearchParams, useRouter } from 'expo-router';

import { useWork } from '@/features/work/hooks/useWork';
import { WorkPlayer } from '@/features/work/components/WorkPlayer';
import { BackButton } from '@/ui/BackButton';
import { ScreenMessage } from '@/ui/ScreenMessage';

export default function WorkScreen() {
  const router = useRouter();
  const active = useIsFocused();
  const { id } = useLocalSearchParams<{ id: string }>();
  const { work, notFound, isLoading } = useWork(id);

  const header = <BackButton onPress={() => (router.canGoBack() ? router.back() : router.replace('/'))} />;

  // notFound 先判斷：重新取得回 404 時，快取裡可能還有舊資料。
  if (notFound || !work?.playbackUrl) {
    const message = notFound ? '這支作品已經看不到了' : isLoading ? null : '無法載入作品，請返回後再試一次';
    return <ScreenMessage header={header} message={message} />;
  }

  return <WorkPlayer work={work} active={active} header={header} onOpenDesigner={() => router.push(`/designers/${work.designer.userId}`)} />;
}
