import { useQueryClient } from '@tanstack/react-query';
import { useCallback } from 'react';

import type { ApiError } from '@/api/fetcher';
import { getGetMeQueryKey } from '@/api/gen/endpoints/auth/auth';
import {
  getGetMyDesignerApplicationQueryKey,
  useCreateDesignerApplication,
  useGetMyDesignerApplication,
} from '@/api/gen/endpoints/designer/designer';

// useMyDesignerApplication 取得最近一筆申請：null 表示沒申請過，undefined 表示還不知道（載入中或失敗）。
export const useMyDesignerApplication = () => {
  const { data, isLoading, refetch } = useGetMyDesignerApplication();
  return {
    application: data?.status === 200 ? data.data.application : undefined,
    isLoading,
    // 固定的函式：頁面拿來當 useFocusEffect 的 callback 依賴，每次 render 換新的會不斷重取。
    refetch: useCallback(() => {
      void refetch();
    }, [refetch]),
  };
};

// useSubmitDesignerApplication 送出成功後重新取得申請和目前使用者，讓「我的」頁的入口同步。
export const useSubmitDesignerApplication = () => {
  const queryClient = useQueryClient();
  return useCreateDesignerApplication<ApiError>({
    mutation: {
      onSuccess: () =>
        Promise.all([
          queryClient.invalidateQueries({ queryKey: getGetMyDesignerApplicationQueryKey() }),
          queryClient.invalidateQueries({ queryKey: getGetMeQueryKey() }),
        ]),
    },
  });
};
