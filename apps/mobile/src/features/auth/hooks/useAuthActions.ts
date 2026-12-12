import { useCallback } from 'react';

import {
  useCancelAccountDeletion as useCancelAccountDeletionRequest,
  useGetMe,
  useLogin,
  useLogout,
  useRegister,
  useRequestAccountDeletion as useRequestAccountDeletionRequest,
} from '@/api/gen/endpoints/auth/auth';
import type { ApiError } from '@/api/fetcher';

import { usePendingDeletion } from '../pendingDeletion';
import { useAuthStore } from '../store';

// useSignIn 登入成功後把 token 存起來；保護路由會自動切到登入後的頁面。
// 帳號刪除中時不會登入，改把刪除時間和取消憑證放進 usePendingDeletion。
export const useSignIn = () => {
  const signIn = useAuthStore((s) => s.signIn);
  const setPending = usePendingDeletion((s) => s.setPending);
  return useLogin<ApiError>({
    mutation: {
      onError: (error) => {
        if (error.code !== 'ACCOUNT_PENDING_DELETION') {
          return;
        }
        const { deletionScheduledAt, deletionCancelToken } = error.problem ?? {};
        if (typeof deletionScheduledAt === 'string' && typeof deletionCancelToken === 'string') {
          setPending({ scheduledAt: deletionScheduledAt, cancelToken: deletionCancelToken });
        }
      },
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

// useRequestAccountDeletion 申請刪除帳號。後端會撤銷所有 session，所以成功後清掉本機的 token。
export const useRequestAccountDeletion = () => {
  const signOut = useAuthStore((s) => s.signOut);
  return useRequestAccountDeletionRequest<ApiError>({
    mutation: {
      onSuccess: async (res) => {
        if (res.status === 200) {
          await signOut();
        }
      },
    },
  });
};

// useCancelAccountDeletion 取消刪除；成功後和登入成功一樣存 token。
export const useCancelAccountDeletion = () => {
  const signIn = useAuthStore((s) => s.signIn);
  const clear = usePendingDeletion((s) => s.clear);
  return useCancelAccountDeletionRequest<ApiError>({
    mutation: {
      onSuccess: async (res) => {
        if (res.status === 200) {
          await signIn(res.data.token);
          clear();
        }
      },
    },
  });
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
