import { fireEvent, render, screen } from '@testing-library/react-native';

import { SettingsList } from './SettingsList';

const user = { id: 'u1', email: 'amy@example.com', nickname: '小美', createdAt: '2026-12-09T00:00:00Z', isDesigner: false };
const handlers = () => ({ onEditNickname: jest.fn(), onSignOut: jest.fn(), onDeleteAccount: jest.fn() });

describe('SettingsList', () => {
  it('shows the account and the version', async () => {
    await render(<SettingsList user={user} version="1.0.0" {...handlers()} />);

    expect(screen.getByText('小美')).toBeTruthy();
    expect(screen.getByText('amy@example.com')).toBeTruthy();
    expect(screen.queryByRole('button', { name: /Email/ })).toBeNull();
    expect(screen.getByText('版本 1.0.0')).toBeTruthy();
  });

  it.each([
    [/暱稱/, 'onEditNickname'],
    [/登出/, 'onSignOut'],
    [/刪除帳號/, 'onDeleteAccount'],
  ] as const)('%s calls %s', async (name, handler) => {
    const all = handlers();
    await render(<SettingsList user={user} version="1.0.0" {...all} />);

    await fireEvent.press(screen.getByRole('button', { name }));

    expect(all[handler]).toHaveBeenCalled();
  });
});
