import { fireEvent, render, screen } from '@testing-library/react-native';
import { StyleSheet, Text } from 'react-native';
import { SafeAreaInsetsContext } from 'react-native-safe-area-context';

import type { DesignerProfile as Profile } from '@/api/gen/models';

import { DesignerProfile } from './DesignerProfile';

jest.mock('expo-web-browser', () => ({ openBrowserAsync: jest.fn() }));
jest.mock('react-native-safe-area-context', () => require('react-native-safe-area-context/jest/mock').default);

const profile: Profile = {
  userId: 'u1',
  displayName: '小安',
  skills: ['hair', 'nail'],
  instagram: 'amber',
  lineId: 'amber.mori',
  services: [{ id: 's1', name: '染髮', durationMinutes: 150, price: 3200, priceIsStarting: true }],
};

const renderProfile = (props: { profile?: Profile; isOwner?: boolean } = {}) => {
  const handlers = { onEditContact: jest.fn(), onManageServices: jest.fn() };
  return render(<DesignerProfile profile={profile} isOwner={false} works={<Text>作品清單</Text>} {...handlers} {...props} />).then(() => handlers);
};

const openServices = () => fireEvent.press(screen.getByRole('tab', { name: '服務價目' }));

describe('DesignerProfile', () => {
  it('shows the avatar initial, the name, the skills and the Instagram handle', async () => {
    await renderProfile();

    for (const text of ['小', '小安', '美髮 · 美甲', '@amber']) {
      expect(screen.getByText(text)).toBeTruthy();
    }
  });

  it('uses the name as the title without Instagram', async () => {
    await renderProfile({ profile: { ...profile, instagram: undefined } });

    expect(screen.getAllByText('小安')).toHaveLength(2);
  });

  it('starts on the works tab', async () => {
    await renderProfile();

    expect(screen.getByRole('tab', { name: '作品' }).props.accessibilityState.selected).toBe(true);
    expect(screen.getByText('作品清單')).toBeTruthy();
    expect(screen.queryByText('染髮')).toBeNull();
  });

  it('reports scrolling near the bottom of the works tab only', async () => {
    const onWorksEndReached = jest.fn();
    await render(
      <DesignerProfile profile={profile} works={null} isOwner={false} onWorksEndReached={onWorksEndReached} onEditContact={jest.fn()} onManageServices={jest.fn()} />,
    );
    const scroll = (y: number) =>
      fireEvent.scroll(screen.getByTestId('profile-content'), {
        nativeEvent: { contentOffset: { y }, contentSize: { height: 2000 }, layoutMeasurement: { height: 800 } },
      });

    await scroll(100);
    expect(onWorksEndReached).not.toHaveBeenCalled();
    await scroll(1100);
    expect(onWorksEndReached).toHaveBeenCalledTimes(1);

    await openServices();
    await scroll(1100);
    expect(onWorksEndReached).toHaveBeenCalledTimes(1);
  });

  it('shows the service cards', async () => {
    await renderProfile();

    await openServices();

    expect(screen.getByText('染髮')).toBeTruthy();
    expect(screen.getByText('約 150 分鐘 · NT$ 3,200 起')).toBeTruthy();
    expect(screen.queryByText('作品清單')).toBeNull();
  });

  it('says so when there are no services', async () => {
    await renderProfile({ profile: { ...profile, services: [] } });

    await openServices();

    expect(screen.getByText('還沒有服務項目')).toBeTruthy();
  });

  it.each([
    ['the contact bar is shown', profile, 16],
    ['there is no contact bar', { ...profile, instagram: undefined, lineId: undefined }, 50],
  ])('pads the bottom of the content once when %s', async (_, shown, paddingBottom) => {
    await render(
      <SafeAreaInsetsContext.Provider value={{ top: 0, right: 0, bottom: 34, left: 0 }}>
        <DesignerProfile profile={shown} works={null} isOwner={false} onEditContact={jest.fn()} onManageServices={jest.fn()} />
      </SafeAreaInsetsContext.Provider>,
    );

    const content = StyleSheet.flatten(screen.getByTestId('profile-content').props.contentContainerStyle);
    expect(content.paddingBottom).toBe(paddingBottom);
  });

  it('lets the owner manage services and edit contacts', async () => {
    const { onManageServices, onEditContact } = await renderProfile({ isOwner: true });

    await openServices();
    await fireEvent.press(screen.getByRole('button', { name: '管理服務項目' }));
    await fireEvent.press(screen.getByRole('button', { name: '編輯' }));

    expect(onManageServices).toHaveBeenCalled();
    expect(onEditContact).toHaveBeenCalled();
  });

  it('gives a customer no editing actions', async () => {
    await renderProfile();

    await openServices();

    expect(screen.queryByRole('button', { name: '管理服務項目' })).toBeNull();
    expect(screen.queryByRole('button', { name: '編輯' })).toBeNull();
  });
});
