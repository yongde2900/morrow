import { fireEvent, render, screen } from '@testing-library/react-native';

import { DesignerEntry } from './DesignerEntry';

const application = (status: 'pending' | 'rejected' | 'approved') => ({
  id: 'a1',
  status,
  displayName: 'Amy',
  shopName: 'Mori Hair',
  instagram: 'amy',
  skills: ['hair' as const],
  createdAt: '2026-12-11T00:00:00Z',
});

const handlers = () => ({ onApply: jest.fn(), onOpenStatus: jest.fn() });

describe('DesignerEntry', () => {
  it('opens the form when there is no application', async () => {
    const { onApply, onOpenStatus } = handlers();
    await render(<DesignerEntry isDesigner={false} application={null} onApply={onApply} onOpenStatus={onOpenStatus} />);

    await fireEvent.press(screen.getByRole('button', { name: '申請成為設計師' }));

    expect(onApply).toHaveBeenCalled();
    expect(onOpenStatus).not.toHaveBeenCalled();
  });

  it.each([
    ['pending' as const, '設計師申請審核中'],
    ['rejected' as const, '申請未通過，查看原因'],
  ])('opens the status page when %s', async (status, label) => {
    const { onApply, onOpenStatus } = handlers();
    await render(<DesignerEntry isDesigner={false} application={application(status)} onApply={onApply} onOpenStatus={onOpenStatus} />);

    await fireEvent.press(screen.getByRole('button', { name: label }));

    expect(onOpenStatus).toHaveBeenCalled();
    expect(onApply).not.toHaveBeenCalled();
  });

  it.each([null, undefined, application('approved')])('is not pressable for a designer', async (value) => {
    await render(<DesignerEntry isDesigner application={value} {...handlers()} />);

    expect(screen.getByText('你已經是設計師')).toBeTruthy();
    expect(screen.queryByRole('button')).toBeNull();
  });

  // 申請還沒載入（或載入失敗）時不知道狀態，不顯示入口，避免讓審核中的人看到「申請成為設計師」。
  it('renders nothing while the application is unknown', async () => {
    await render(<DesignerEntry isDesigner={false} application={undefined} {...handlers()} />);
    expect(screen.toJSON()).toBeNull();
  });

  // 申請已核准但 /v1/me 還沒重新取得。
  it('shows the designer text for an approved application', async () => {
    await render(<DesignerEntry isDesigner={false} application={application('approved')} {...handlers()} />);

    expect(screen.getByText('你已經是設計師')).toBeTruthy();
    expect(screen.queryByRole('button')).toBeNull();
  });
});
