import { useMemo } from 'react';
import { useInfiniteQuery, useQueryClient } from '@tanstack/react-query';

import { errorMessage } from '@/api/errors';
import { ApiError, type ErrorCode } from '@/api/fetcher';
import {
  getListDesignerWorksQueryKey,
  getListMyWorksQueryKey,
  listMyWorks,
  useCancelMyWork,
  useUpdateMyWork,
} from '@/api/gen/endpoints/work/work';
import type { MyWorkFilter } from '@/api/gen/models';

export type ManageFilter = MyWorkFilter | 'all';

// useManagedWorks 取得自己的作品管理清單，'all' 不帶 filter。
// 'all' 的 query key 和 useWorkList 自己頁面的相同，所以兩邊刻意共用同一份快取（包含處理中作品的 5 秒輪詢）。
// query key 的形狀同 useWorkList（原本的 key 加 'infinite'），用 getListMyWorksQueryKey() 做 prefix 失效能涵蓋兩者。
export const useManagedWorks = (filter: ManageFilter) => {
  const params = filter === 'all' ? undefined : { filter };
  const { data, fetchNextPage, hasNextPage, isFetchingNextPage, isLoading, isError, refetch } = useInfiniteQuery({
    queryKey: [...getListMyWorksQueryKey(params), 'infinite'],
    initialPageParam: undefined as string | undefined,
    queryFn: async ({ pageParam, signal }) => {
      const response = await listMyWorks(pageParam ? { ...params, cursor: pageParam } : params, { signal });
      // fetcher 已把非 2xx 轉成 ApiError；這裡擋掉其他 2xx，免得被當成空清單。
      if (response.status !== 200) throw new ApiError(response.status, 'UNEXPECTED_RESPONSE', 'unexpected response');
      return response.data;
    },
    getNextPageParam: (last) => last.nextCursor,
  });
  const works = useMemo(() => data?.pages.flatMap((page) => page.items) ?? [], [data?.pages]);
  return { works, fetchNextPage, hasNextPage, isFetchingNextPage, isLoading, isError, refetch };
};

// useWorkActions 提供下架、重新上架、置頂（update）和刪除（remove）；成功後讓自己的清單和設計師頁的作品失效（designerId 還不知道時只失效自己的清單）。
export const useWorkActions = (designerId: string | undefined) => {
  const queryClient = useQueryClient();
  const onSuccess = async () => {
    await Promise.all([
      queryClient.invalidateQueries({ queryKey: getListMyWorksQueryKey() }),
      designerId ? queryClient.invalidateQueries({ queryKey: getListDesignerWorksQueryKey(designerId) }) : undefined,
    ]);
  };
  const update = useUpdateMyWork<ApiError>({ mutation: { onSuccess } });
  const remove = useCancelMyWork<ApiError>({ mutation: { onSuccess } });
  return { update, remove };
};

const actionMessages: Partial<Record<ErrorCode, string>> = {
  WORK_STATUS_CONFLICT: '作品狀態已經改變，請重新整理',
  WORK_NOT_FOUND: '這支作品已經不存在',
};

export const workActionError = (error: unknown): string => errorMessage(error, actionMessages);
