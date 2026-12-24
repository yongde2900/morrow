import { fireEvent, render, screen } from '@testing-library/react-native';

import { ProfileHeader } from './ProfileHeader';

const user = { id: 'u1', email: 'amy@example.com', nickname: '😀小美', createdAt: new Date(2026, 11, 20, 10).toISOString(), isDesigner: false };

describe('ProfileHeader', () => {
  it('shows the nickname, its first character and the joined day', async () => {
    await render(<ProfileHeader user={user} onOpenSettings={jest.fn()} now={new Date(2026, 11, 24, 8)} />);

    expect(screen.getByText('😀小美')).toBeTruthy();
    expect(screen.getByText('😀')).toBeTruthy();
    expect(screen.getByText('加入 Morrow 第 5 天')).toBeTruthy();
  });

  it('opens settings', async () => {
    const onOpenSettings = jest.fn();
    await render(<ProfileHeader user={user} onOpenSettings={onOpenSettings} />);

    await fireEvent.press(screen.getByRole('button', { name: '設定' }));

    expect(onOpenSettings).toHaveBeenCalled();
  });

  it('shows no text while the user is loading', async () => {
    await render(<ProfileHeader user={undefined} onOpenSettings={jest.fn()} />);

    expect(screen.queryByText(/加入 Morrow/)).toBeNull();
    expect(screen.queryByText('載入中…')).toBeNull();
  });
});
