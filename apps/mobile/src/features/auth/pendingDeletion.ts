import { create } from 'zustand';

// 登入回 ACCOUNT_PENDING_DELETION 時拿到的資料。只存在記憶體：取消憑證不寫進裝置，也不放進路由參數。
type PendingDeletion = { scheduledAt: string; cancelToken: string };

type PendingDeletionState = {
  pending: PendingDeletion | null;
  setPending: (pending: PendingDeletion) => void;
  clear: () => void;
};

export const usePendingDeletion = create<PendingDeletionState>((set) => ({
  pending: null,
  setPending: (pending) => set({ pending }),
  clear: () => set({ pending: null }),
}));
