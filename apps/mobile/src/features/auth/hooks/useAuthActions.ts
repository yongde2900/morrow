import { useCallback } from 'react';

import { useGetMe, useLogin, useLogout, useRegister } from '@/api/gen/endpoints/auth/auth';
import type { ApiError } from '@/api/fetcher';

import { useAuthStore } from '../store';

// useSignIn 登入成功後把 token 存起來；保護路由會自動切到登入後的頁面。
export const useSignIn = () => {
  const signIn = useAuthStore((s) => s.signIn);
  return useLogin<ApiError>({
    mutation: {
      onSuccess: async (res) => {
        if (res.status === 200) {
          await signIn(res.data.token);
        }
      },
    },
  });
};

// useSignUp 註冊成功後直接登入。
export const useSignUp = () => {
  const signIn = useAuthStore((s) => s.signIn);
  return useRegister<ApiError>({
    mutation: {
      onSuccess: async (res) => {
        if (res.status === 201) {
          await signIn(res.data.token);
        }
      },
    },
  });
};

// useSignOut 通知後端登出；不論成功與否都清掉本機的 token（查詢快取由 useClearQueryCacheOnSignOut 清）。
export const useSignOut = () => {
  const signOut = useAuthStore((s) => s.signOut);
  const { mutate } = useLogout({
    mutation: {
      onSettled: async () => {
        await signOut();
      },
    },
  });
  return () => mutate();
};

// useCurrentUser 取得目前登入的使用者；token 失效時 fetcher 會登出。
export const useCurrentUser = () => {
  const { data, isLoading, refetch } = useGetMe();
  return {
    user: data?.status === 200 ? data.data : undefined,
    isLoading,
    refetch: useCallback(() => {
      void refetch();
    }, [refetch]),
  };
};
