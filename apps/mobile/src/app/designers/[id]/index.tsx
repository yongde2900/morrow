import { useLocalSearchParams, useRouter } from 'expo-router';
import { ActivityIndicator } from 'react-native';

import { useCurrentUser } from '@/features/auth/hooks/useAuthActions';
import { DesignerProfile } from '@/features/designer/components/DesignerProfile';
import { useDesignerProfile } from '@/features/designer/hooks/useDesignerProfile';
import { WorkGrid } from '@/features/work/components/WorkGrid';
import { useWorkList } from '@/features/work/hooks/useWorkList';
import { visibility } from '@/features/work/visibility';
import { BackButton } from '@/ui/BackButton';
import { ScreenMessage } from '@/ui/ScreenMessage';
import { colors } from '@/ui/theme';

export default function DesignerScreen() {
  const router = useRouter();
  const { id } = useLocalSearchParams<{ id: string }>();
  const { user, isLoading: userLoading } = useCurrentUser();
  const { profile, notFound, isLoading } = useDesignerProfile(id);
  const isOwner = user?.id === id;
  const list = useWorkList(id, isOwner, !userLoading);
  // 使用者還沒確定時 list 沒有在查，所以也算載入中；載入中不顯示空狀態。
  const worksLoading = userLoading || list.isLoading;

  // 顧客看得到的作品進這位設計師的影片流；其他狀態的作品不能放進影片流，維持開單支作品頁。
  const openWork = (workId: string) => {
    const work = list.works.find((w) => w.id === workId);
    if (work && visibility(work) === 'public') router.push(`/designers/${id}/works?start=${workId}`);
    else router.push(`/works/${workId}`);
  };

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
      isOwner={isOwner}
      works={
        worksLoading ? (
          <ActivityIndicator accessibilityLabel="載入作品" color={colors.muted} style={{ marginTop: 32 }} />
        ) : (
          <WorkGrid
            works={list.works}
            isOwner={isOwner}
            onOpen={openWork}
            onUpload={() => router.push('/works/new')}
            onManage={() => router.push('/designer/works')}
          />
        )
      }
      // 捲動事件會連續觸發，而 fetchNextPage 預設會取消進行中的請求再重送：載入中不呼叫；
      // cancelRefetch: false 讓重繪前的連續事件也不會重送。
      onWorksEndReached={() => list.hasNextPage && !list.isFetchingNextPage && list.fetchNextPage({ cancelRefetch: false })}
      onEditContact={() => router.push('/designer/contact')}
      onManageServices={() => router.push('/designer/services')}
    />
  );
}
