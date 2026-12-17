import { render } from '@testing-library/react-native';

import TabsLayout from '@/app/(tabs)/_layout';
import { colors } from '@/ui/theme';

jest.mock('react-native-safe-area-context', () => ({
  useSafeAreaInsets: () => ({ top: 0, bottom: 34, left: 0, right: 0 }),
}));

jest.mock('expo-symbols', () => ({ SymbolView: () => null }));

type Options = {
  title: string;
  tabBarStyle: { height: number; backgroundColor: string; borderTopWidth: number };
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

  it('draws the home bar dark and the me bar light, as on the canvas', async () => {
    await render(<TabsLayout />);
    const [home, me] = screens.map((s) => s.options);
    expect(home.tabBarStyle).toMatchObject({ backgroundColor: colors.tabBarDark, borderTopWidth: 0, height: 8 + 52 + 34 });
    expect(home.tabBarActiveTintColor).toBe(colors.onAccent);
    expect(home.tabBarInactiveTintColor).toBe(colors.onDarkInactive);
    expect(me.tabBarStyle).toMatchObject({ backgroundColor: colors.surface, borderTopWidth: 1, height: 8 + 52 + 34 });
    expect(me.tabBarActiveTintColor).toBe(colors.accent);
    expect(me.tabBarInactiveTintColor).toBe(colors.muted);
  });
});
