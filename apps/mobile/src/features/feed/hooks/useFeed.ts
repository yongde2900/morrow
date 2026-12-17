import { useInfiniteQuery } from '@tanstack/react-query';

import { getFeed, getGetFeedQueryKey } from '@/api/gen/endpoints/feed/feed';

// useFeed 取得影片流，依 cursor 分頁。和 useWorkList 不同，非 200 會丟錯：影片流要顯示失敗並讓使用者重試。
// query key 加 'infinite'：理由同 useWorkList（infinite 的快取資料形狀不同）。
export const useFeed = () => {
  const { data, fetchNextPage, hasNextPage, isFetchingNextPage, isLoading, isError, refetch } = useInfiniteQuery({
    queryKey: [...getGetFeedQueryKey(), 'infinite'],
    initialPageParam: undefined as string | undefined,
    queryFn: async ({ pageParam, signal }) => {
      const response = await getFeed(pageParam ? { cursor: pageParam } : undefined, { signal });
      if (response.status !== 200) throw new Error(`feed: ${response.status}`);
      return response.data;
    },
    getNextPageParam: (last) => last.nextCursor,
  });
  return {
    works: data?.pages.flatMap((page) => page.items) ?? [],
    fetchNextPage: () => void fetchNextPage(),
    hasNextPage,
    isFetchingNextPage,
    isLoading,
    // 只有第一頁失敗才算；後面的頁失敗時已經有影片可看。
    isError: isError && !data,
    refetch: () => void refetch(),
  };
};
