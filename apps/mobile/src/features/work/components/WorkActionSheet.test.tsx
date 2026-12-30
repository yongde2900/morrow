import { fireEvent, render, screen } from '@testing-library/react-native';
import { Alert } from 'react-native';

import type { Work } from '@/api/gen/models';

import { WorkActionSheet } from './WorkActionSheet';

jest.mock('react-native-safe-area-context', () => require('react-native-safe-area-context/jest/mock').default);

const work = (overrides: Partial<Work> = {}): Work =>
  ({
    id: 'w1',
    status: 'published',
    description: '霧感染髮',
    tags: [],
    createdAt: '2026-12-01T00:00:00Z',
    designer: { id: 'd1', name: 'A' },
    unlisted: false,
    pinned: false,
    ...overrides,
  }) as Work;

const setup = async (w: Work, props: Partial<React.ComponentProps<typeof WorkActionSheet>> = {}) => {
  const handlers = { onEdit: jest.fn(), onPublish: jest.fn(), onPin: jest.fn(), onUnlist: jest.fn(), onDelete: jest.fn(), onClose: jest.fn() };
  await render(<WorkActionSheet work={w} pending={false} {...handlers} {...props} />);
  return handlers;
};

const has = (name: string) => screen.queryByRole('button', { name }) !== null;

describe('WorkActionSheet', () => {
  it('offers pin, unlist and delete for a public work', async () => {
    const { onPin, onUnlist } = await setup(work());
    await fireEvent.press(screen.getByRole('button', { name: '置頂到個人頁最前面' }));
    expect(onPin).toHaveBeenCalledWith(true);
    await fireEvent.press(screen.getByRole('button', { name: '下架（顧客暫時看不到）' }));
    expect(onUnlist).toHaveBeenCalledWith(true);
    expect(has('刪除作品')).toBe(true);
  });

  it('offers unpin for a pinned work', async () => {
    const { onPin } = await setup(work({ pinned: true }));
    expect(has('置頂到個人頁最前面')).toBe(false);
    await fireEvent.press(screen.getByRole('button', { name: '取消置頂' }));
    expect(onPin).toHaveBeenCalledWith(false);
  });

  it('offers relist and delete for an unlisted work', async () => {
    const { onUnlist } = await setup(work({ unlisted: true }));
    expect(has('置頂到個人頁最前面')).toBe(false);
    expect(has('下架（顧客暫時看不到）')).toBe(false);
    await fireEvent.press(screen.getByRole('button', { name: '重新上架' }));
    expect(onUnlist).toHaveBeenCalledWith(false);
    expect(has('刪除作品')).toBe(true);
  });

  it('shows the reason and only delete for an admin takedown', async () => {
    await setup(work({ status: 'hidden', hiddenReason: '違規內容' }));
    expect(screen.getByText('下架原因：違規內容')).toBeTruthy();
    expect(has('置頂到個人頁最前面')).toBe(false);
    expect(has('重新上架')).toBe(false);
    expect(has('下架（顧客暫時看不到）')).toBe(false);
    expect(has('刪除作品')).toBe(true);
  });

  it('offers edit, publish and delete for a draft', async () => {
    const { onPublish } = await setup(work({ status: 'draft', durationMs: 20_000 }));
    expect(has('編輯作品')).toBe(true);
    expect(has('置頂到個人頁最前面')).toBe(false);
    expect(has('下架（顧客暫時看不到）')).toBe(false);
    expect(has('重新上架')).toBe(false);
    expect(has('刪除作品')).toBe(true);
    await fireEvent.press(screen.getByRole('button', { name: '發布作品' }));
    expect(onPublish).toHaveBeenCalled();
  });

  it('does not offer editing or pinning for a draft that is not converted yet', async () => {
    await setup(work({ status: 'draft', pinned: true }));
    expect(has('編輯作品')).toBe(false);
    expect(has('取消置頂')).toBe(false);
    expect(has('發布作品')).toBe(true);
  });

  it('does not offer unpin for a pinned draft', async () => {
    await setup(work({ status: 'draft', pinned: true, durationMs: 20_000 }));
    expect(has('取消置頂')).toBe(false);
  });

  it('does not offer publish for non-drafts', async () => {
    await setup(work());
    expect(has('發布作品')).toBe(false);
  });

  it.each(['processing', 'failed'] as const)('only offers delete for a %s work', async (status) => {
    await setup(work({ status }));
    expect(has('置頂到個人頁最前面')).toBe(false);
    expect(has('下架（顧客暫時看不到）')).toBe(false);
    expect(has('重新上架')).toBe(false);
    expect(has('刪除作品')).toBe(true);
  });

  it.each([
    ['public', { status: 'published', unlisted: false }],
    ['unlisted', { status: 'published', unlisted: true }],
    ['hidden', { status: 'hidden', hiddenReason: '違規' }],
  ] as const)('offers editing for %s works', async (_name, patch) => {
    const { onEdit } = await setup(work(patch));
    await fireEvent.press(screen.getByRole('button', { name: '編輯作品' }));
    expect(onEdit).toHaveBeenCalled();
  });

  it.each(['processing', 'failed'] as const)('does not offer editing for %s works', async (status) => {
    await setup(work({ status }));
    expect(has('編輯作品')).toBe(false);
  });

  it('confirms before deleting', async () => {
    const alert = jest.spyOn(Alert, 'alert').mockImplementation(() => {});
    const { onDelete } = await setup(work());
    await fireEvent.press(screen.getByRole('button', { name: '刪除作品' }));
    expect(onDelete).not.toHaveBeenCalled();
    expect(alert).toHaveBeenCalledWith('刪除這支作品？', '刪除後無法復原，影片也會一起刪除。', [
      { text: '取消', style: 'cancel' },
      { text: '刪除', style: 'destructive', onPress: expect.any(Function) },
    ]);
    alert.mock.calls[0][2]![1].onPress!();
    expect(onDelete).toHaveBeenCalled();
    alert.mockRestore();
  });

  it('disables the actions while pending', async () => {
    const alert = jest.spyOn(Alert, 'alert').mockImplementation(() => {});
    const { onPin } = await setup(work(), { pending: true });
    await fireEvent.press(screen.getByRole('button', { name: '置頂到個人頁最前面' }));
    await fireEvent.press(screen.getByRole('button', { name: '刪除作品' }));
    expect(onPin).not.toHaveBeenCalled();
    expect(alert).not.toHaveBeenCalled();
    alert.mockRestore();
  });

  it('shows an error as an alert', async () => {
    await setup(work(), { error: '發生錯誤，請稍後再試' });
    expect(screen.getByRole('alert')).toHaveTextContent('發生錯誤，請稍後再試');
  });

  it('shows the description and a subtitle with the status and service', async () => {
    await setup(work({ service: { id: 's1', name: '染髮', price: 100, priceIsStarting: false } }));
    expect(screen.getByRole('header')).toHaveTextContent('霧感染髮');
    expect(screen.getByText('已發布 · 關聯服務：染髮')).toBeTruthy();
  });

  it('shows only the status when there is no service', async () => {
    await setup(work({ unlisted: true }));
    expect(screen.getByText('已下架')).toBeTruthy();
  });

  it('closes', async () => {
    const { onClose } = await setup(work());
    await fireEvent.press(screen.getByRole('button', { name: '關閉' }));
    expect(onClose).toHaveBeenCalled();
  });
});
