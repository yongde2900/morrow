import { useIsFocused, useLocalSearchParams, useRouter } from 'expo-router';
import { useEffect, useMemo, useState } from 'react';
import { StyleSheet, useWindowDimensions, View } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';

import { useCurrentUser } from '@/features/auth/hooks/useAuthActions';
import { FeedEnd } from '@/features/feed/components/FeedEnd';
import { FeedPager } from '@/features/feed/components/FeedPager';
import type { FeedSource } from '@/features/feed/types';
import { WorkInfo } from '@/features/work/components/WorkInfo';
import { visibility } from '@/features/work/visibility';
import { useWorkList } from '@/features/work/hooks/useWorkList';
import { BackButton } from '@/ui/BackButton';
import { colors } from '@/ui/theme';

// 設計師作品影片流：從設計師頁點進來，用和首頁相同的 FeedPager 播這位設計師已發布的作品，從 start 那支開始。
export default function DesignerWorksFeedScreen() {
  const router = useRouter();
  const insets = useSafeAreaInsets();
  const { height } = useWindowDimensions();
  const active = useIsFocused();
  const { id, start } = useLocalSearchParams<{ id: string; start?: string }>();
  const { user, isLoading: userLoading } = useCurrentUser();
  const list = useWorkList(id, user?.id === id, !userLoading);
  // 處理中、失敗、兩種下架的作品不能播；index 以公開的清單計算。
  const works = useMemo(() => list.works.filter((work) => visibility(work) === 'public'), [list.works]);
  const loading = userLoading || list.isLoading;
  const found = works.findIndex((work) => work.id === start);

  // 起始位置只在第一次找到時決定；之後清單變動（例如那支被下架）不再改它，FeedPager 也只讀一次。
  const [initialIndex, setInitialIndex] = useState<number | null>(null);
  if (initialIndex === null && !loading && found >= 0) setInitialIndex(found);

  const { hasNextPage, isFetchingNextPage, isFetchNextPageError, fetchNextPage } = list;
  useEffect(() => {
    if (initialIndex !== null || loading) return;
    // 已經載好的頁裡沒有那支：還有下一頁就繼續載，載完仍沒有（例如剛被下架）或下一頁載入失敗就改開單支播放頁。
    if (hasNextPage && !isFetchNextPageError) {
      if (!isFetchingNextPage) fetchNextPage({ cancelRefetch: false });
    } else {
      router.replace(start ? `/works/${start}` : `/designers/${id}`);
    }
  }, [initialIndex, loading, hasNextPage, isFetchingNextPage, isFetchNextPageError, fetchNextPage, router, start, id]);

  const goBack = () => (router.canGoBack() ? router.back() : router.replace(`/designers/${id}`));
  const header = (
    <View pointerEvents="box-none" style={[styles.header, { top: insets.top + 8 }]}>
      <View style={styles.back}>
        <BackButton onPress={goBack} />
      </View>
    </View>
  );

  if (initialIndex === null) {
    return (
      <View style={styles.screen}>
        <FeedEnd height={height} variant="loading" />
        {header}
      </View>
    );
  }

  // 翻頁交給 useWorkList；這裡沒有載入失敗的畫面，也沒有重試。
  const source: FeedSource = {
    works,
    fetchNextPage: () => void fetchNextPage({ cancelRefetch: false }),
    hasNextPage,
    isFetchingNextPage,
    isLoading: false,
    isError: false,
    refetch: () => {},
  };

  return (
    <View style={styles.screen}>
      <FeedPager
        source={source}
        initialIndex={initialIndex}
        active={active}
        header={header}
        bottomInset={insets.bottom + 8}
        renderOverlay={(work, { expanded, onToggleExpanded, bottomInset }) => (
          <WorkInfo
            work={work}
            expanded={expanded}
            onToggleExpanded={onToggleExpanded}
            bottomInset={bottomInset}
            onOpenDesigner={goBack}
            onContact={goBack}
          />
        )}
      />
    </View>
  );
}

const styles = StyleSheet.create({
  screen: { flex: 1, backgroundColor: colors.ink },
  // 樣式同 WorkPlayer 的返回鍵。
  header: { position: 'absolute', left: 24 },
  back: { backgroundColor: colors.surface, borderRadius: 22, paddingLeft: 10 },
});
