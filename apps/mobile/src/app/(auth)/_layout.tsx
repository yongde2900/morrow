import { Stack } from 'expo-router';

// 未登入時先顯示登入頁。
export const unstable_settings = { anchor: 'login' };

export default function AuthLayout() {
  return <Stack screenOptions={{ headerShown: false }} />;
}
