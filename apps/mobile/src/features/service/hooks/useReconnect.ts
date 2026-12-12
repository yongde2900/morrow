import { useQueryClient } from '@tanstack/react-query';
import { useEffect } from 'react';
import { AppState } from 'react-native';

import { getAppConfig } from '@/api/gen/endpoints/app/app';

import { useServiceStatus } from '../store';

const checkTimeoutMs = 3_000;
const retryDelayMs = 1_000;

// useReconnect 在服務無法使用時反覆檢查 API，恢復後重新載入查詢。App 在背景時暫停。
export function useReconnect() {
  const queryClient = useQueryClient();
  const status = useServiceStatus((s) => s.status);

  useEffect(() => {
    if (status !== 'unavailable') {
      return;
    }

    let next: ReturnType<typeof setTimeout> | undefined;
    // 進行中的檢查；null 代表沒有。被取消的檢查不再是 current，結果一律忽略。
    let current: AbortController | null = null;

    const check = async () => {
      clearTimeout(next);
      const controller = new AbortController();
      current = controller;
      const timeout = setTimeout(() => controller.abort(), checkTimeoutMs);
      let ok = false;
      try {
        await getAppConfig({ signal: controller.signal });
        ok = true;
      } catch {
        // 連不上、逾時或非 2xx 都算這次檢查失敗。
      }
      clearTimeout(timeout);

      if (current !== controller) {
        return;
      }
      if (ok) {
        useServiceStatus.getState().markAvailable();
        void queryClient.invalidateQueries();
        return;
      }
      current = null;
      next = setTimeout(() => void check(), retryDelayMs);
    };

    const stop = () => {
      clearTimeout(next);
      current?.abort();
      current = null;
    };

    const subscription = AppState.addEventListener('change', (state) => {
      if (state === 'background') {
        stop();
      } else if (state === 'active' && !current) {
        void check();
      }
    });
    if (AppState.currentState !== 'background') {
      void check();
    }

    return () => {
      subscription.remove();
      stop();
    };
  }, [status, queryClient]);
}
