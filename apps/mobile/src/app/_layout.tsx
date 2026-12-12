import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { Stack } from 'expo-router';
import { useEffect } from 'react';

import { useClearQueryCacheOnSignOut } from '@/features/auth/hooks/useClearQueryCacheOnSignOut';
import { initAuth, useAuthStore } from '@/features/auth/store';
import { ServiceUnavailableOverlay } from '@/features/service/components/ServiceUnavailableOverlay';
import { initServiceStatus } from '@/features/service/store';

initAuth();
initServiceStatus();

const queryClient = new QueryClient();

function RootNavigator() {
  useClearQueryCacheOnSignOut();
  const status = useAuthStore((s) => s.status);
  const hydrate = useAuthStore((s) => s.hydrate);

  useEffect(() => {
    void hydrate();
  }, [hydrate]);

  // 讀取 secure-store 期間先不顯示任何頁面，避免閃一下登入頁。
  if (status === 'loading') {
    return null;
  }

  return (
    <Stack screenOptions={{ headerShown: false }}>
      <Stack.Protected guard={status === 'signedIn'}>
        <Stack.Screen name="index" />
        <Stack.Screen name="designer/apply" />
        <Stack.Screen name="designer/application" />
        <Stack.Screen name="designer/contact" />
        <Stack.Screen name="designers/[id]" />
        <Stack.Screen name="account/delete" />
      </Stack.Protected>
      <Stack.Protected guard={status === 'signedOut'}>
        <Stack.Screen name="(auth)" />
      </Stack.Protected>
    </Stack>
  );
}

export default function RootLayout() {
  return (
    <QueryClientProvider client={queryClient}>
      <RootNavigator />
      {/* 放在 RootNavigator 外面：auth 還在 loading、沒有 Stack 時也要蓋得上。 */}
      {/* M8 是疊在 Stack 上的一般 View。之後若有 presentation 為 modal／formSheet 的畫面，要改用
          react-native-screens 的 FullWindowOverlay 或 RN Modal，否則 M8 會被蓋住。 */}
      <ServiceUnavailableOverlay />
    </QueryClientProvider>
  );
}
