import { useEffect, useState, type ReactNode } from 'react';
import { AppState, FlatList, StyleSheet, View, type NativeScrollEvent, type NativeSyntheticEvent } from 'react-native';

import type { Work } from '@/api/gen/models';
import { PrimaryButton } from '@/ui/PrimaryButton';
import { ScreenMessage } from '@/ui/ScreenMessage';
import { colors } from '@/ui/theme';

import { useCoverPrefetch } from '../hooks/useCoverPrefetch';
import { useFeed } from '../hooks/useFeed';
import { usePlayerPool } from '../hooks/usePlayerPool';
import { FeedEnd } from './FeedEnd';
import { FeedItem } from './FeedItem';

type Props = {
  active: boolean; // 首頁分頁在前景
  header?: ReactNode; // 疊在深色畫面上的左上角內容；載入失敗的淺色畫面不顯示
  bottomInset: number; // 分頁列高度，傳給 renderOverlay
  renderOverlay: (work: Work, state: { expanded: boolean; onToggleExpanded: () => void; bottomInset: number }) => ReactNode;
};

const END = 'end';
const prefetchAhead = 5; // 停在倒數第 5 支就載下一頁

// FeedPager 是一次一支的上下滑影片流。current 只在滑動停下來時更新，拖曳途中不換（預載、翻頁、倒回都跟著 current）；
// 但播放跟著畫面：換成別支的那一刻，目前這支暫停、畫面上那支開始播。
export function FeedPager({ active, header, bottomInset, renderOverlay }: Props) {
  const { works, fetchNextPage, hasNextPage, isFetchingNextPage, isLoading, isError, refetch } = useFeed();
  const [height, setHeight] = useState(0);
  const [current, setCurrent] = useState(0);
  // 畫面上正對著的是第幾支：滑動途中就更新，播放跟著它。
  const [onScreen, setOnScreen] = useState(0);
  // 使用者暫停和展開都只屬於目前這支：current 改變時一起重設。
  const [userPaused, setUserPaused] = useState(false);
  const [expanded, setExpanded] = useState(false);
  const [appActive, setAppActive] = useState(AppState.currentState === 'active');

  useEffect(() => {
    const subscription = AppState.addEventListener('change', (state) => setAppActive(state === 'active'));
    return () => subscription.remove();
  }, []);

  // 畫面上正對著的那支一接手就播（準備好的話），不等滑動停下來。
  const playIndex = active && appActive && !userPaused ? onScreen : null;
  const { playerFor } = usePlayerPool(works, current, playIndex);
  useCoverPrefetch(works, current);

  // 頂端下拉過頭時 offset 是負的，夾在 0，不讓第一支被當成離開。
  const pageAt = (event: NativeSyntheticEvent<NativeScrollEvent>) =>
    Math.max(0, Math.round(event.nativeEvent.contentOffset.y / height));

  const track = (event: NativeSyntheticEvent<NativeScrollEvent>) => {
    setOnScreen(pageAt(event));
  };

  // 放手時沒有速度就不會有 momentum，直接在這裡停下來；有速度則等 momentum 結束。
  const endDrag = (event: NativeSyntheticEvent<NativeScrollEvent>) => {
    if ((event.nativeEvent.velocity?.y ?? 0) === 0) settle(event);
  };

  const settle = (event: NativeSyntheticEvent<NativeScrollEvent>) => {
    const next = pageAt(event);
    setOnScreen(next);
    if (next !== current) {
      setCurrent(next);
      setUserPaused(false);
      setExpanded(false);
    }
    // 在滑動停下來時判斷，不放在 effect：載入失敗後 effect 會一直重試。
    if (next >= works.length - prefetchAhead && hasNextPage && !isFetchingNextPage) fetchNextPage();
  };

  let content: ReactNode = null;
  if (height > 0 && isError) {
    content = (
      <View style={styles.error}>
        <ScreenMessage header={null} message="影片載入失敗" />
        <View style={[styles.retry, { paddingBottom: bottomInset + 16 }]}>
          <PrimaryButton label="重試" disabled={false} onPress={refetch} />
        </View>
      </View>
    );
  } else if (height > 0 && works.length === 0) {
    content = <FeedEnd height={height} variant={isLoading || hasNextPage ? 'loading' : 'empty'} />;
  } else if (height > 0) {
    content = (
      <FlatList
        testID="feed-list"
        data={[...works, END] as (Work | typeof END)[]}
        keyExtractor={(item) => (item === END ? END : item.id)}
        getItemLayout={(_, index) => ({ length: height, offset: height * index, index })}
        renderItem={({ item, index }) =>
          item === END ? (
            <FeedEnd height={height} variant={hasNextPage ? 'loading' : 'end'} />
          ) : (
            <FeedItem
              work={item}
              height={height}
              player={playerFor(index)}
              isCurrent={index === current}
              onTogglePlay={() => setUserPaused((value) => !value)}
              overlay={renderOverlay(item, {
                expanded: index === current && expanded,
                onToggleExpanded: () => setExpanded((value) => !value),
                bottomInset,
              })}
            />
          )
        }
        pagingEnabled={false}
        snapToInterval={height}
        snapToAlignment="start"
        disableIntervalMomentum
        decelerationRate="fast"
        showsVerticalScrollIndicator={false}
        windowSize={3}
        initialNumToRender={2}
        maxToRenderPerBatch={2}
        removeClippedSubviews
        onScroll={track}
        scrollEventThrottle={16}
        scrollsToTop={false}
        onScrollEndDrag={endDrag}
        onMomentumScrollEnd={settle}
      />
    );
  }

  return (
    <View testID="feed-pager" style={styles.pager} onLayout={(event) => setHeight(event.nativeEvent.layout.height)}>
      {content}
      {height > 0 && !isError ? header : null}
    </View>
  );
}

const styles = StyleSheet.create({
  pager: { flex: 1, backgroundColor: colors.ink },
  error: { flex: 1, backgroundColor: colors.ground },
  retry: { paddingHorizontal: 24, paddingTop: 16 },
});
