import { fireEvent, render, screen } from '@testing-library/react-native';

import { ApplicationStatus } from './ApplicationStatus';

jest.mock('react-native-safe-area-context', () => require('react-native-safe-area-context/jest/mock').default);

const base = {
  id: 'a1',
  displayName: 'Amy',
  shopName: 'Mori Hair',
  instagram: 'amy.hair',
  skills: ['hair' as const, 'makeup' as const],
  createdAt: new Date(2026, 0, 5, 12).toISOString(),
};

describe('ApplicationStatus', () => {
  it('shows a pending application', async () => {
    await render(<ApplicationStatus application={{ ...base, status: 'pending' }} onReapply={jest.fn()} />);

    for (const text of ['審核中', '2026/01/05', 'Amy', 'Mori Hair', '@amy.hair', '美髮', '彩妝']) {
      expect(screen.getByText(text)).toBeTruthy();
    }
    expect(screen.queryByRole('button', { name: '重新申請' })).toBeNull();
  });

  it('shows the rejection reason and lets the user reapply', async () => {
    const onReapply = jest.fn();
    await render(
      <ApplicationStatus application={{ ...base, status: 'rejected', rejectionReason: 'IG 找不到作品' }} onReapply={onReapply} />,
    );

    expect(screen.getByText('申請未通過')).toBeTruthy();
    expect(screen.getByText('IG 找不到作品')).toBeTruthy();
    await fireEvent.press(screen.getByRole('button', { name: '重新申請' }));
    expect(onReapply).toHaveBeenCalled();
  });

  it('shows an approved application', async () => {
    await render(<ApplicationStatus application={{ ...base, status: 'approved' }} onReapply={jest.fn()} />);

    expect(screen.getByText('你已經是設計師')).toBeTruthy();
    expect(screen.queryByRole('button')).toBeNull();
  });
});
