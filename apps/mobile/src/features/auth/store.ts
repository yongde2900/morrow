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
    const token = await SecureStore.getItemAsync(TOKEN_KEY);
    set({ token, status: token ? 'signedIn' : 'signedOut' });
  },
  signIn: async (token) => {
    await SecureStore.setItemAsync(TOKEN_KEY, token);
    set({ token, status: 'signedIn' });
  },
  signOut: async () => {
    await SecureStore.deleteItemAsync(TOKEN_KEY);
    set({ token: null, status: 'signedOut' });
  },
}));

// 所有 API 請求都帶目前的 token；後端回 UNAUTHENTICATED 時登出，保護路由會帶回登入頁。
configureFetcher({
  getToken: () => useAuthStore.getState().token,
  onUnauthorized: () => {
    void useAuthStore.getState().signOut();
  },
});
