import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { Stack } from 'expo-router';
import { useEffect } from 'react';
import { StyleSheet } from 'react-native';
import { GestureHandlerRootView } from 'react-native-gesture-handler';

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
        <Stack.Screen name="(tabs)" />
        <Stack.Screen name="designer/apply" />
        <Stack.Screen name="designer/application" />
        <Stack.Screen name="designer/contact" />
        <Stack.Screen name="designer/services" />
        <Stack.Screen name="designer/works" />
        <Stack.Screen name="designers/[id]/index" />
        <Stack.Screen name="designers/[id]/works" />
        {/* iOS 26 的整頁滑動返回會搶走封面進度條往右的拖曳；左緣滑動返回仍然可用。 */}
        <Stack.Screen name="works/new" options={{ fullScreenGestureEnabled: false }} />
        <Stack.Screen name="works/edit/[id]" options={{ fullScreenGestureEnabled: false }} />
        <Stack.Screen name="works/[id]" />
        <Stack.Screen name="settings/index" />
        <Stack.Screen name="settings/nickname" />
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
      {/* 手勢（M10 拖曳排序）需要在根部包一層。 */}
      <GestureHandlerRootView style={styles.root}>
        <RootNavigator />
      </GestureHandlerRootView>
      {/* 放在 RootNavigator 外面：auth 還在 loading、沒有 Stack 時也要蓋得上。 */}
      {/* M8 是疊在 Stack 上的一般 View。之後若有 presentation 為 modal／formSheet 的畫面，要改用
          react-native-screens 的 FullWindowOverlay 或 RN Modal，否則 M8 會被蓋住。 */}
      <ServiceUnavailableOverlay />
    </QueryClientProvider>
  );
}

const styles = StyleSheet.create({
  root: { flex: 1 },
});
