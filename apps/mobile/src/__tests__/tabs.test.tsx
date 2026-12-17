import { render, screen } from '@testing-library/react-native';

import TabsLayout from '@/app/(tabs)/_layout';

jest.mock('expo-router/native-tabs', () => {
  const { Text, View } = require('react-native');
  const NativeTabs = ({ children }: { children: React.ReactNode }) => <View>{children}</View>;
  const Trigger = ({ children }: { children: React.ReactNode }) => <View>{children}</View>;
  Trigger.displayName = 'Trigger';
  const Label = ({ children }: { children: string }) => <Text>{children}</Text>;
  const Icon = () => null;
  NativeTabs.Trigger = Trigger;
  Trigger.Label = Label;
  Trigger.Icon = Icon;
  return { NativeTabs, Label, Icon };
});

describe('TabsLayout', () => {
  it('shows only the home and me tabs', async () => {
    await render(<TabsLayout />);
    expect(screen.getByText('首頁')).toBeTruthy();
    expect(screen.getByText('我的')).toBeTruthy();
    expect(screen.queryByText('追蹤')).toBeNull();
    expect(screen.queryByText('探索')).toBeNull();
    expect(screen.queryByText('預約')).toBeNull();
  });
});
