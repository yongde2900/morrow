import { useQueryClient } from '@tanstack/react-query';
import { useEffect } from 'react';

import { useAuthStore } from '../store';

// useClearQueryCacheOnSignOut 在登出後清掉查詢快取，不論是使用者按登出還是 token 失效被登出，
// 避免下一個登入的帳號看到上一個帳號的資料。
export const useClearQueryCacheOnSignOut = () => {
  const queryClient = useQueryClient();
  const status = useAuthStore((s) => s.status);
  useEffect(() => {
    if (status === 'signedOut') {
      queryClient.clear();
    }
  }, [status, queryClient]);
};
