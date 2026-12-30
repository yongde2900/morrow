import { fireEvent, render, screen } from '@testing-library/react-native';
import { StyleSheet } from 'react-native';

import type { Work } from '@/api/gen/models';
import { colors } from '@/ui/theme';

import { ManageWorkList } from './ManageWorkList';

const work = (overrides: Partial<Work> = {}): Work =>
  ({
    id: 'w1',
    status: 'published',
    description: '霧感染髮',
    tags: [
      { id: 't1', name: '染髮' },
      { id: 't2', name: '霧感' },
    ],
    coverUrl: 'https://example.com/c.jpg',
    createdAt: '2026-12-01T00:00:00Z',
    designer: { id: 'd1', name: 'A' },
    unlisted: false,
    pinned: false,
    ...overrides,
  }) as Work;

const setup = async (props: Partial<React.ComponentProps<typeof ManageWorkList>> = {}) => {
  const handlers = { onChangeFilter: jest.fn(), onRetry: jest.fn(), onEndReached: jest.fn(), onOpenActions: jest.fn(), onUpload: jest.fn() };
  await render(<ManageWorkList filter="all" works={[work()]} isLoading={false} {...handlers} {...props} />);
  return handlers;
};

describe('ManageWorkList', () => {
  it('shows all five filter buttons in order in a horizontal scroller', async () => {
    await setup();
    const names = ['全部', '已發布', '草稿', '已下架', '被管理員下架'];
    expect(screen.getAllByRole('button').slice(0, 5).map((b) => b.props.accessibilityLabel)).toEqual(names);
    for (const name of names) {
      expect(screen.getByRole('button', { name })).toBeTruthy();
    }
    expect(screen.getByTestId('manage-filters').props.horizontal).toBe(true);
  });

  it('changes the filter and marks the selected one', async () => {
    const { onChangeFilter } = await setup({ filter: 'published' });
    expect(screen.getByRole('button', { name: '已發布' }).props.accessibilityState).toMatchObject({ selected: true });
    expect(screen.getByRole('button', { name: '全部' }).props.accessibilityState).toMatchObject({ selected: false });
    expect(screen.getByRole('button', { name: '被管理員下架' })).toBeTruthy();
    await fireEvent.press(screen.getByRole('button', { name: '已下架' }));
    expect(onChangeFilter).toHaveBeenCalledWith('unlisted');
  });

  it('filters by drafts', async () => {
    const { onChangeFilter } = await setup();
    await fireEvent.press(screen.getByRole('button', { name: '草稿' }));
    expect(onChangeFilter).toHaveBeenCalledWith('draft');
  });

  it('labels a draft with the draft chip colour', async () => {
    await setup({ works: [work({ status: 'draft' })] });
    const label = screen.getAllByText('草稿').find((node) => StyleSheet.flatten(node.props.style).color === colors.muted)!;
    expect(label).toBeTruthy();
    const chip = label.parent!;
    expect(StyleSheet.flatten(chip.props.style).backgroundColor).toBe(colors.draftChip);
  });

  it('shows a row with service, tags, pin and status', async () => {
    await setup({
      works: [work({ pinned: true, service: { id: 's1', name: '染髮', price: 3200, priceIsStarting: true } })],
    });
    expect(screen.getByText('霧感染髮')).toBeTruthy();
    expect(screen.getByText('關聯服務：染髮')).toBeTruthy();
    expect(screen.getByText('#染髮 #霧感')).toBeTruthy();
    expect(screen.getByText('置頂')).toBeTruthy();
    expect(screen.getAllByText('已發布')).toHaveLength(2); // 篩選鈕和狀態標籤
  });

  it('omits the service line, pin and falls back to a default name', async () => {
    await setup({ works: [work({ description: '' })] });
    expect(screen.getByText('作品')).toBeTruthy();
    expect(screen.queryByText(/關聯服務/)).toBeNull();
    expect(screen.queryByText('置頂')).toBeNull();
  });

  it('fades the cover of unlisted and hidden works only', async () => {
    await setup({
      works: [
        work({ id: 'a' }),
        work({ id: 'b', unlisted: true }),
        work({ id: 'c', status: 'hidden' }),
        work({ id: 'd', status: 'processing' }),
        work({ id: 'e', status: 'failed' }),
      ],
    });
    const opacity = (id: string) => StyleSheet.flatten(screen.getByTestId(`manage-cover-${id}`).props.style).opacity;
    expect(opacity('a')).toBeUndefined();
    expect(opacity('b')).toBe(0.45);
    expect(opacity('c')).toBe(0.45);
    expect(screen.queryByTestId('manage-cover-d')).toBeNull();
    expect(screen.queryByTestId('manage-cover-e')).toBeNull();
    expect(screen.getByText('處理中')).toBeTruthy();
  });

  it('shows a spinner while loading', async () => {
    await setup({ works: [], isLoading: true });
    expect(screen.getByTestId('manage-loading')).toBeTruthy();
    expect(screen.queryByText('這裡還沒有作品')).toBeNull();
  });

  it('shows the error with a retry instead of the empty state', async () => {
    const { onRetry } = await setup({ works: [], error: '無法載入作品，請稍後再試' });
    expect(screen.getByText('無法載入作品，請稍後再試')).toBeTruthy();
    expect(screen.queryByText('這裡還沒有作品')).toBeNull();
    await fireEvent.press(screen.getByRole('button', { name: '重試' }));
    expect(onRetry).toHaveBeenCalled();
  });

  it('opens the actions of a work', async () => {
    const w = work();
    const { onOpenActions } = await setup({ works: [w] });
    await fireEvent.press(screen.getByRole('button', { name: '更多操作：霧感染髮' }));
    expect(onOpenActions).toHaveBeenCalledWith(w);
  });

  it('invites uploading when there are no works at all', async () => {
    const { onUpload } = await setup({ works: [] });
    expect(screen.getByText('這裡還沒有作品')).toBeTruthy();
    await fireEvent.press(screen.getByRole('button', { name: '上傳第一支作品' }));
    expect(onUpload).toHaveBeenCalled();
  });

  it('shows a plain empty state for other filters', async () => {
    await setup({ filter: 'unlisted', works: [] });
    expect(screen.getByText('沒有符合的作品')).toBeTruthy();
    expect(screen.queryByRole('button', { name: '上傳第一支作品' })).toBeNull();
  });

  it('loads the next page at the end of the list', async () => {
    const { onEndReached } = await setup();
    await fireEvent(screen.getByTestId('manage-list'), 'onEndReached');
    expect(onEndReached).toHaveBeenCalled();
  });
});
