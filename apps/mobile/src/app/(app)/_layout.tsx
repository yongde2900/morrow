import { Stack } from 'expo-router';

// 登入後才能看的頁面；根 layout 只在登入時開放這個群組。
export default function AppLayout() {
  return (
    <Stack screenOptions={{ headerShown: false }}>
      {/* 排在最前面：登入後和沒有指定頁面時先開首頁。 */}
      <Stack.Screen name="(tabs)" />
      {/* iOS 26 的整頁滑動返回會搶走封面進度條往右的拖曳；左緣滑動返回仍然可用。 */}
      <Stack.Screen name="works/new" options={{ fullScreenGestureEnabled: false }} />
      <Stack.Screen name="works/edit/[id]" options={{ fullScreenGestureEnabled: false }} />
    </Stack>
  );
}
