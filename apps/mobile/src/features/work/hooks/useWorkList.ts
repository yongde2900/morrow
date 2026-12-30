import { useMemo } from 'react';
import { useInfiniteQuery } from '@tanstack/react-query';

import {
  getListDesignerWorksQueryKey,
  getListMyWorksQueryKey,
  listDesignerWorks,
  listMyWorks,
} from '@/api/gen/endpoints/work/work';
import type { Work } from '@/api/gen/models';

const pollIntervalMs = 5000;
const processingWindowMs = 60 * 60 * 1000;

// 一小時內建立還在處理中的作品會很快完成；更舊的多半卡住了（由 server 對帳轉成 failed），不值得一直輪詢。
// 還沒轉檔完成的草稿（沒有 durationMs）狀態維持 draft，轉完只多了 durationMs，所以也要輪詢。
const hasRecentProcessing = (works: Work[]) =>
  works.some(
    (work) =>
      (work.status === 'processing' || (work.status === 'draft' && work.durationMs == null)) &&
      Date.now() - Date.parse(work.createdAt) < processingWindowMs,
  );

// useWorkList 取得設計師頁的作品，依 cursor 分頁。自己的頁面打 /v1/me/works（所有狀態都有），別人的只有已發布的。
// orval 沒有產生 infinite 版的 hook，所以用 useInfiniteQuery 包產生的函式；query key 在原本的 key 後面加 'infinite'，
// 因為 infinite 的快取資料形狀不同，不能和一般的 query 共用；用原本的 key 做 prefix 失效仍然有效。
// enabled：頁面還不知道誰是自己時先不要查，免得自己的頁面先打別人的 API。
export const useWorkList = (designerId: string, isOwner: boolean, enabled = true) => {
  const { data, fetchNextPage, hasNextPage, isFetchingNextPage, isFetchNextPageError, isLoading } = useInfiniteQuery({
    enabled,
    queryKey: [...(isOwner ? getListMyWorksQueryKey() : getListDesignerWorksQueryKey(designerId)), 'infinite'],
    initialPageParam: undefined as string | undefined,
    queryFn: async ({ pageParam, signal }) => {
      const params = pageParam ? { cursor: pageParam } : undefined;
      const response = isOwner ? await listMyWorks(params, { signal }) : await listDesignerWorks(designerId, params, { signal });
      return response.status === 200 ? response.data : { items: [] as Work[] };
    },
    getNextPageParam: (last) => last.nextCursor,
    refetchInterval: (query) =>
      isOwner && hasRecentProcessing(query.state.data?.pages.flatMap((page) => page.items) ?? []) ? pollIntervalMs : false,
  });
  // 用 data?.pages 當依賴，讓 works 在沒有新資料時維持同一個陣列（理由同 useFeed）。
  const works = useMemo(() => data?.pages.flatMap((page) => page.items) ?? [], [data?.pages]);
  return { works, fetchNextPage, hasNextPage, isFetchingNextPage, isFetchNextPageError, isLoading };
};
