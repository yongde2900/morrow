import { useQueryClient } from '@tanstack/react-query';

import { ApiError } from '@/api/fetcher';
import { getGetMeQueryKey, type getMeResponse } from '@/api/gen/endpoints/auth/auth';
import { getGetDesignerQueryKey, useGetDesigner } from '@/api/gen/endpoints/designer/designer';

const isNotFound = (error: unknown) => error instanceof ApiError && error.status === 404;

// useDesignerProfile 取得設計師頁。notFound：不是設計師或已隱藏，重試也不會變，所以不重試。
export const useDesignerProfile = (userId: string) => {
  const { data, error, isLoading } = useGetDesigner(userId, {
    query: { retry: (count, failure) => !isNotFound(failure) && count < 3 },
  });
  return {
    profile: data?.status === 200 ? data.data : undefined,
    notFound: isNotFound(error),
    isLoading,
  };
};

// useInvalidateMyDesignerPage 在改了自己的資料後讓自己的設計師頁失效；自己的 id 取自 /v1/me 的快取。
// 呼叫端必須已經載入 /v1/me（useCurrentUser）；沒有快取時什麼都不做，設計師頁會停在舊資料。
export const useInvalidateMyDesignerPage = () => {
  const queryClient = useQueryClient();
  return () => {
    const me = queryClient.getQueryData<getMeResponse>(getGetMeQueryKey());
    return me?.status === 200
      ? queryClient.invalidateQueries({ queryKey: getGetDesignerQueryKey(me.data.id), exact: true })
      : Promise.resolve();
  };
};
