import { create } from 'zustand';

import { configureFetcher } from '@/api/fetcher';

type ServiceStatusState = {
  status: 'available' | 'unavailable';
  markUnavailable: () => void;
  markAvailable: () => void;
};

export const useServiceStatus = create<ServiceStatusState>((set) => ({
  status: 'available',
  markUnavailable: () => set({ status: 'unavailable' }),
  markAvailable: () => set({ status: 'available' }),
}));

// initServiceStatus 讓任何 API 請求遇到服務無法使用時都記到這裡。根 layout 在模組層、任何請求之前呼叫一次。
export const initServiceStatus = () => {
  configureFetcher({ onServiceUnavailable: () => useServiceStatus.getState().markUnavailable() });
};
