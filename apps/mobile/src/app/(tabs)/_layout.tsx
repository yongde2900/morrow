import { Tabs } from 'expo-router/js-tabs';
import { SymbolView, type SymbolViewProps } from 'expo-symbols';
import type { ComponentProps } from 'react';
import { type ColorValue, Text } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';

import { colors, fonts } from '@/ui/theme';

// 分頁列照畫布畫：首頁（Main.dc.html）深色、我的（Me.dc.html）淺色。
// 列的樣式取自目前這個畫面的 options，所以每個畫面各自設定。
const contentHeight = 52;
const paddingTop = 8;

type ScreenOptions = NonNullable<ComponentProps<typeof Tabs.Screen>['options']>;

type Look = { background: string; border?: string; active: string; inactive: string };

const dark: Look = { background: colors.tabBarDark, active: colors.onAccent, inactive: colors.onDarkInactive };
const light: Look = { background: colors.surface, border: colors.divider, active: colors.accent, inactive: colors.muted };

function screenOptions(
  look: Look,
  title: string,
  icon: SymbolViewProps['name'],
  bottomInset: number,
): ScreenOptions {
  return {
    title,
    headerShown: false,
    tabBarActiveTintColor: look.active,
    tabBarInactiveTintColor: look.inactive,
    tabBarStyle: {
      // 高度包含 Tabs 加上的底部 safe area padding。
      height: paddingTop + contentHeight + bottomInset,
      paddingTop,
      backgroundColor: look.background,
      borderTopWidth: look.border ? 1 : 0,
      borderTopColor: look.border,
    },
    tabBarItemStyle: { gap: 4 },
    tabBarLabelStyle: { fontSize: 11 },
    tabBarLabel: ({ focused, color, children }) => (
      <Label focused={focused} color={color}>
        {children}
      </Label>
    ),
    tabBarIcon: ({ color }) => <SymbolView name={icon} size={24} tintColor={color} />,
  };
}

function Label({ focused, color, children }: { focused: boolean; color: ColorValue; children: string }) {
  return (
    <Text style={{ fontSize: 11, color, fontFamily: focused ? fonts.bold : fonts.regular }}>{children}</Text>
  );
}

export default function TabsLayout() {
  const insets = useSafeAreaInsets();
  return (
    <Tabs>
      <Tabs.Screen name="index" options={screenOptions(dark, '首頁', 'house', insets.bottom)} />
      <Tabs.Screen name="me" options={screenOptions(light, '我的', 'person', insets.bottom)} />
    </Tabs>
  );
}
