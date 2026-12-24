import { useQueryClient } from '@tanstack/react-query';

import type { ApiError } from '@/api/fetcher';
import { getGetMeQueryKey, useUpdateMe } from '@/api/gen/endpoints/auth/auth';

// useUpdateNickname 儲存成功後直接把回傳的使用者寫進 /v1/me 的快取，回到「我的」立刻看到新暱稱。
export const useUpdateNickname = () => {
  const queryClient = useQueryClient();
  return useUpdateMe<ApiError>({
    mutation: {
      onSuccess: (res) => {
        if (res.status === 200) {
          queryClient.setQueryData(getGetMeQueryKey(), res);
        }
      },
    },
  });
};
