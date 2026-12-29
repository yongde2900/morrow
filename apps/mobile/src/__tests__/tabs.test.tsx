import { render } from '@testing-library/react-native';

import TabsLayout from '@/app/(app)/(tabs)/_layout';
import { colors } from '@/ui/theme';
import type { ReactElement } from 'react';

jest.mock('react-native-safe-area-context', () => ({
  useSafeAreaInsets: () => ({ top: 0, bottom: 34, left: 0, right: 0 }),
}));

jest.mock('expo-symbols', () => ({ SymbolView: () => null }));

type Options = {
  title: string;
  tabBarStyle: { height: number; position: string; backgroundColor: string; borderTopWidth: number };
  tabBarIcon: (p: { color: string }) => ReactElement<Record<string, unknown>>;
  tabBarActiveTintColor: string;
  tabBarInactiveTintColor: string;
};
const screens: { name: string; options: Options }[] = [];

jest.mock('expo-router/js-tabs', () => {
  const Tabs = ({ children }: { children: React.ReactNode }) => <>{children}</>;
  const Screen = (props: { name: string; options: Options }) => {
      screens.push(props);
      return null;
    };
    Screen.displayName = 'Screen';
    Tabs.Screen = Screen;
  return { Tabs };
});

describe('TabsLayout', () => {
  beforeEach(() => {
    screens.length = 0;
  });

  it('shows only the home and me tabs, in that order', async () => {
    await render(<TabsLayout />);
    expect(screens.map((s) => s.name)).toEqual(['index', 'me']);
    expect(screens.map((s) => s.options.title)).toEqual(['首頁', '我的']);
    for (const gone of ['追蹤', '探索', '預約']) {
      expect(screens.some((s) => s.options.title === gone)).toBe(false);
    }
  });

  it('draws both bars transparent and floating over the screen', async () => {
    await render(<TabsLayout />);
    const [home, me] = screens.map((s) => s.options);
    for (const o of [home, me]) {
      expect(o.tabBarStyle).toMatchObject({
        position: 'absolute',
        backgroundColor: 'transparent',
        borderTopWidth: 0,
        height: 8 + 52 + 34,
      });
    }
    expect(home.tabBarActiveTintColor).toBe(colors.onAccent);
    expect(home.tabBarInactiveTintColor).toBe(colors.onDarkInactive);
    expect(me.tabBarActiveTintColor).toBe(colors.accent);
    expect(me.tabBarInactiveTintColor).toBe(colors.muted);
  });

  it('hides the icons from VoiceOver so the buttons read only their labels', async () => {
    await render(<TabsLayout />);
    for (const { options } of screens) {
      expect(options.tabBarIcon({ color: colors.onAccent }).props).toMatchObject({
        accessible: false,
        accessibilityElementsHidden: true,
        importantForAccessibility: 'no-hide-descendants',
      });
    }
  });
});
