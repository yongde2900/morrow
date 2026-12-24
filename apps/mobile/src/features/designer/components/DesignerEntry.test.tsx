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

const handlers = () => ({ onApply: jest.fn(), onOpenStatus: jest.fn(), onOpenProfile: jest.fn(), onUpload: jest.fn() });

describe('DesignerEntry', () => {
  it('opens the form when there is no application', async () => {
    const { onApply, onOpenStatus, onOpenProfile, onUpload } = handlers();
    await render(<DesignerEntry isDesigner={false} application={null} onApply={onApply} onOpenStatus={onOpenStatus} onOpenProfile={onOpenProfile} onUpload={onUpload} />);

    await fireEvent.press(screen.getByRole('button', { name: /申請成為設計師/ }));

    expect(onApply).toHaveBeenCalled();
    expect(onOpenStatus).not.toHaveBeenCalled();
  });

  it.each([
    ['pending' as const, '設計師申請審核中'],
    ['rejected' as const, '申請未通過，查看原因'],
  ])('opens the status page when %s', async (status, label) => {
    const { onApply, onOpenStatus, onOpenProfile, onUpload } = handlers();
    await render(<DesignerEntry isDesigner={false} application={application(status)} onApply={onApply} onOpenStatus={onOpenStatus} onOpenProfile={onOpenProfile} onUpload={onUpload} />);

    await fireEvent.press(screen.getByRole('button', { name: new RegExp(label) }));

    expect(onOpenStatus).toHaveBeenCalled();
    expect(onApply).not.toHaveBeenCalled();
  });

  it.each([null, undefined, application('approved')])('opens the designer page for a designer (%#)', async (value) => {
    const all = handlers();
    await render(<DesignerEntry isDesigner application={value} {...all} />);

    await fireEvent.press(screen.getByRole('button', { name: /我的設計師頁/ }));

    expect(all.onOpenProfile).toHaveBeenCalled();
    expect(all.onApply).not.toHaveBeenCalled();
    expect(all.onOpenStatus).not.toHaveBeenCalled();
  });

  it('offers uploading a work to a designer', async () => {
    const all = handlers();
    await render(<DesignerEntry isDesigner application={null} {...all} />);

    await fireEvent.press(screen.getByRole('button', { name: /上傳作品/ }));

    expect(all.onUpload).toHaveBeenCalled();
    expect(all.onOpenProfile).not.toHaveBeenCalled();
  });

  it('does not offer uploading to a non-designer', async () => {
    await render(<DesignerEntry isDesigner={false} application={null} {...handlers()} />);
    expect(screen.queryByRole('button', { name: /上傳作品/ })).toBeNull();
  });

  // 申請還沒載入（或載入失敗）時不知道狀態，不顯示入口，避免讓審核中的人看到「申請成為設計師」。
  it('renders nothing while the application is unknown', async () => {
    await render(<DesignerEntry isDesigner={false} application={undefined} {...handlers()} />);
    expect(screen.toJSON()).toBeNull();
  });

  // 申請已核准但 /v1/me 還沒重新取得。
  it('offers the designer page for an approved application', async () => {
    await render(<DesignerEntry isDesigner={false} application={application('approved')} {...handlers()} />);

    expect(screen.getByRole('button', { name: /我的設計師頁/ })).toBeTruthy();
  });
});
