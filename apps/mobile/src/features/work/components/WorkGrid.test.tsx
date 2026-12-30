import { fireEvent, render, screen } from '@testing-library/react-native';
import { StyleSheet } from 'react-native';

import type { Work } from '@/api/gen/models';

import { WorkGrid } from './WorkGrid';

const base: Work = {
  id: 'w1',
  status: 'published',
  description: '',
  tags: [],
  coverUrl: 'https://cdn.test/w1.jpg',
  unlisted: false,
  pinned: false,
  createdAt: '2026-12-14T00:00:00Z',
  designer: { userId: 'u1', displayName: '小安' },
};

const renderGrid = async (works: Work[], isOwner = true) => {
  const handlers = { onOpen: jest.fn(), onUpload: jest.fn(), onManage: jest.fn() };
  await render(<WorkGrid works={works} isOwner={isOwner} {...handlers} />);
  return handlers;
};

describe('WorkGrid', () => {
  it('shows the owner a manage button that opens the manage screen', async () => {
    const { onManage } = await renderGrid([base]);
    await fireEvent.press(screen.getByRole('button', { name: '管理作品' }));
    expect(onManage).toHaveBeenCalledTimes(1);
  });

  it('does not show the manage button on someone else\'s page', async () => {
    await renderGrid([base], false);
    expect(screen.queryByRole('button', { name: '管理作品' })).toBeNull();
  });

  it('shows a published work with a 9:16 cover, three to a row, and opens it', async () => {
    const { onOpen } = await renderGrid([base]);

    const cover = screen.getByTestId('work-cover-w1');
    expect(cover.props.source).toEqual({ uri: 'https://cdn.test/w1.jpg' });
    expect(screen.getByTestId('work-w1').props.style).toEqual(
      expect.objectContaining({ width: '33.3333%', aspectRatio: 9 / 16 }),
    );
    await fireEvent.press(screen.getByTestId('work-w1'));
    expect(onOpen).toHaveBeenCalledWith('w1');
  });

  it('shows a spinner without a cover while processing, and does not open it', async () => {
    const { onOpen } = await renderGrid([{ ...base, status: 'processing', coverUrl: undefined }]);

    expect(screen.getByText('處理中')).toBeTruthy();
    expect(screen.getByTestId('work-spinner-w1')).toBeTruthy();
    expect(screen.queryByTestId('work-cover-w1')).toBeNull();
    await fireEvent.press(screen.getByTestId('work-w1'));
    expect(onOpen).not.toHaveBeenCalled();
  });

  it('shows the failure reason and does not open a failed work', async () => {
    const { onOpen } = await renderGrid([
      { ...base, status: 'failed', coverUrl: undefined, failureReason: 'too_long' },
    ]);

    expect(screen.getByText('處理失敗')).toBeTruthy();
    expect(screen.getByText('影片超過 120 秒')).toBeTruthy();
    await fireEvent.press(screen.getByTestId('work-w1'));
    expect(onOpen).not.toHaveBeenCalled();
  });

  it('marks pinned works', async () => {
    await renderGrid([{ ...base, pinned: true }], false);

    expect(screen.getByText('置頂')).toBeTruthy();
  });

  it('marks pinned works on the owner page', async () => {
    await renderGrid([{ ...base, pinned: true }], true);

    expect(screen.getByText('置頂')).toBeTruthy();
  });

  it('shows a faded cover for an unlisted work and opens it', async () => {
    const { onOpen } = await renderGrid([{ ...base, unlisted: true, description: '層次剪' }]);

    expect(screen.getByText('已下架')).toBeTruthy();
    expect(StyleSheet.flatten(screen.getByTestId(`work-cover-${base.id}`).props.style).opacity).toBe(0.45);

    await fireEvent.press(screen.getByRole('button', { name: '已下架：層次剪' }));

    expect(onOpen).toHaveBeenCalledWith(base.id);
  });

  it('shows a faded cover for a hidden work and opens it', async () => {
    const { onOpen } = await renderGrid([
      { ...base, status: 'hidden', hiddenReason: '違反社群規範', description: '層次剪', coverUrl: 'https://example.com/signed.jpg' },
    ]);

    expect(screen.getByText('被管理員下架')).toBeTruthy();
    expect(screen.getByText('違反社群規範')).toBeTruthy();
    expect(StyleSheet.flatten(screen.getByTestId(`work-cover-${base.id}`).props.style).opacity).toBe(0.45);

    await fireEvent.press(screen.getByRole('button', { name: '被管理員下架：層次剪' }));

    expect(onOpen).toHaveBeenCalledWith(base.id);
  });

  it('opens a draft that has a video, with a faded cover', async () => {
    const { onOpen } = await renderGrid([{ ...base, status: 'draft', durationMs: 5000, description: '層次剪' }]);

    expect(StyleSheet.flatten(screen.getByTestId(`work-cover-${base.id}`).props.style).opacity).toBe(0.45);
    expect(screen.queryByTestId(`work-spinner-${base.id}`)).toBeNull();
    await fireEvent.press(screen.getByRole('button', { name: '草稿：層次剪' }));
    expect(onOpen).toHaveBeenCalledWith(base.id);
  });

  it('shows a spinner for a draft still processing and does not open it', async () => {
    const { onOpen } = await renderGrid([{ ...base, status: 'draft', durationMs: undefined }]);

    expect(screen.getByTestId(`work-spinner-${base.id}`)).toBeTruthy();
    await fireEvent.press(screen.getByTestId(`work-${base.id}`));
    expect(onOpen).not.toHaveBeenCalled();
  });

  it('tells visitors there are no works yet', async () => {
    await renderGrid([], false);

    expect(screen.getByText('還沒有作品')).toBeTruthy();
    expect(screen.queryByRole('button', { name: '上傳第一支作品' })).toBeNull();
  });

  it('invites the owner to upload the first work', async () => {
    const { onUpload } = await renderGrid([]);

    expect(screen.getByText('這裡還沒有作品')).toBeTruthy();
    await fireEvent.press(screen.getByRole('button', { name: '上傳第一支作品' }));
    expect(onUpload).toHaveBeenCalledTimes(1);
  });

  it('shows the owner an upload button above their works, but not visitors', async () => {
    const { onUpload } = await renderGrid([base]);

    await fireEvent.press(screen.getByRole('button', { name: '上傳作品' }));
    expect(onUpload).toHaveBeenCalledTimes(1);
  });

  it('has no upload button for visitors', async () => {
    await renderGrid([base], false);

    expect(screen.queryByRole('button', { name: '上傳作品' })).toBeNull();
  });
});
