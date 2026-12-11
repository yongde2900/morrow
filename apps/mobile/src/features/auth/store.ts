import * as SecureStore from 'expo-secure-store';
import { create } from 'zustand';

import { configureFetcher } from '@/api/fetcher';

const TOKEN_KEY = 'morrow.session-token';

type AuthState = {
  status: 'loading' | 'signedOut' | 'signedIn';
  token: string | null;
  // hydrate 在 App 啟動時從 secure-store 讀回 token。
  hydrate: () => Promise<void>;
  signIn: (token: string) => Promise<void>;
  signOut: () => Promise<void>;
};

export const useAuthStore = create<AuthState>((set) => ({
  status: 'loading',
  token: null,
  hydrate: async () => {
    let token: string | null = null;
    try {
      token = await SecureStore.getItemAsync(TOKEN_KEY);
    } catch {
      // 讀不到（例如重新安裝後 keystore 無法解密）就當成未登入，不能卡在 loading。
    }
    set({ token, status: token ? 'signedIn' : 'signedOut' });
  },
  signIn: async (token) => {
    await SecureStore.setItemAsync(TOKEN_KEY, token);
    set({ token, status: 'signedIn' });
  },
  signOut: async () => {
    // 先更新狀態：就算刪除 secure-store 失敗，也不能停在帶著失效 token 的登入狀態。
    set({ token: null, status: 'signedOut' });
    await SecureStore.deleteItemAsync(TOKEN_KEY).catch(() => {});
  },
}));

// initAuth 讓所有 API 請求都帶目前的 token；後端回 UNAUTHENTICATED 時登出，保護路由會帶回登入頁。
// 根 layout 在模組層、任何請求之前呼叫一次。
export const initAuth = () => {
  configureFetcher({
    getToken: () => useAuthStore.getState().token,
    onUnauthorized: () => {
      void useAuthStore.getState().signOut();
    },
  });
};
