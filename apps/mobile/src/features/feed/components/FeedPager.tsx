import { useEffect, useRef, useState, type ReactNode } from 'react';
import { AppState, FlatList, StyleSheet, View, type NativeScrollEvent, type NativeSyntheticEvent } from 'react-native';

import type { Work } from '@/api/gen/models';
import { PrimaryButton } from '@/ui/PrimaryButton';
import { ScreenMessage } from '@/ui/ScreenMessage';
import { colors } from '@/ui/theme';

import { windowFor } from '../slots';
import { useCoverPrefetch } from '../hooks/useCoverPrefetch';
import { usePlayerPool } from '../hooks/usePlayerPool';
import type { FeedSource } from '../types';
import { FeedEnd } from './FeedEnd';
import { FeedItem } from './FeedItem';

type Props = {
  source: FeedSource; // 影片清單和翻頁，由頁面提供
  initialIndex?: number; // 一開始就停在第幾支（預設 0）；只在第一次 render 讀
  active: boolean; // 這個影片流在前景
  header?: ReactNode; // 疊在深色畫面上的左上角內容；載入失敗的淺色畫面不顯示
  bottomInset: number; // 分頁列高度，傳給 renderOverlay
  renderOverlay: (work: Work, state: { expanded: boolean; onToggleExpanded: () => void; bottomInset: number }) => ReactNode;
};

const END = 'end';
const prefetchAhead = 5; // 停在倒數第 5 支就載下一頁

// FeedPager 是一次一支的上下滑影片流。onScreen 是畫面上正對著的那支，滑動途中就更新：播放、封面預載、翻頁都跟著它。
// 播放器的預載範圍跟著 windowIndex：跟著畫面但有滯後（離視窗超過 0.6 頁才換，停下來時對齊），連續快滑時預載才跟得上。
// 翻頁每個 index 只判斷一次，載入失敗要等下一次換支才重試。current 只在滑動停下來時更新：重設使用者暫停和展開、決定倒回（彈回來的不倒回）。
export function FeedPager({ source, initialIndex = 0, active, header, bottomInset, renderOverlay }: Props) {
  const { works, fetchNextPage, hasNextPage, isFetchingNextPage, isLoading, isError, refetch } = source;
  const [height, setHeight] = useState(0);
  const [current, setCurrent] = useState(initialIndex);
  // 畫面上正對著的是第幾支：滑動途中就更新，播放跟著它。
  const [onScreen, setOnScreen] = useState(initialIndex);
  // 播放器視窗的中心：在兩支中間來回晃時不動（見 windowFor），播放仍照 onScreen。
  const [windowIndex, setWindowIndex] = useState(initialIndex);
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
  const { playerFor } = usePlayerPool(works, windowIndex, current, playIndex);
  useCoverPrefetch(works, onScreen);

  // 在 onScroll 換支和停下來時判斷，不放在 effect：載入失敗後 effect 會一直重試。
  const loadMore = (index: number) => {
    if (index >= works.length - prefetchAhead && hasNextPage && !isFetchingNextPage) fetchNextPage();
  };
  const trackedIndex = useRef(initialIndex); // 上一次 onScroll 看到的那支，同一支的連續事件不重複判斷

  // 頂端下拉過頭時 offset 是負的，夾在 0，不讓第一支被當成離開。
  const pageAt = (event: NativeSyntheticEvent<NativeScrollEvent>) =>
    Math.max(0, Math.round(event.nativeEvent.contentOffset.y / height));

  const track = (event: NativeSyntheticEvent<NativeScrollEvent>) => {
    const next = pageAt(event);
    setOnScreen(next);
    const page = Math.max(0, event.nativeEvent.contentOffset.y / height);
    setWindowIndex((previous) => windowFor(page, previous));
    if (next !== trackedIndex.current) {
      trackedIndex.current = next;
      loadMore(next);
    }
  };

  // 放手時沒有速度就不會有 momentum，直接在這裡停下來；有速度則等 momentum 結束。
  const endDrag = (event: NativeSyntheticEvent<NativeScrollEvent>) => {
    if ((event.nativeEvent.velocity?.y ?? 0) === 0) settle(event);
  };

  const settle = (event: NativeSyntheticEvent<NativeScrollEvent>) => {
    const next = pageAt(event);
    setOnScreen(next);
    setWindowIndex(next);
    const alreadyChecked = trackedIndex.current === next; // onScroll 換到這支時已經判斷過翻頁
    trackedIndex.current = next;
    if (next !== current) {
      setCurrent(next);
      setUserPaused(false);
      setExpanded(false);
    }
    if (!alreadyChecked) loadMore(next);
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
        initialScrollIndex={initialIndex}
        // 一起給 contentOffset，第一幀就在起始那格，不先露出 offset 0 的空白。
        contentOffset={{ x: 0, y: initialIndex * height }}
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
