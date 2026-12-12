import { useQueryClient } from '@tanstack/react-query';

import type { ApiError } from '@/api/fetcher';
import { useUpdateMyDesignerContact } from '@/api/gen/endpoints/designer/designer';

// useUpdateContact 儲存成功後讓設計師頁的查詢失效，回到 M3 時看到新的聯繫方式。
export const useUpdateContact = () => {
  const queryClient = useQueryClient();
  return useUpdateMyDesignerContact<ApiError>({
    mutation: {
      // 只有自己能改自己的頁面，但這裡不知道自己的 id，所以讓所有設計師頁失效。
      onSuccess: () =>
        queryClient.invalidateQueries({ predicate: (query) => String(query.queryKey[0]).startsWith('/v1/designers/') }),
    },
  });
};
