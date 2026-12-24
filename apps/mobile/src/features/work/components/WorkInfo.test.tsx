import { fireEvent, render, screen } from '@testing-library/react-native';

import type { Work } from '@/api/gen/models';

import { WorkInfo } from './WorkInfo';

const work: Work = {
  id: 'w1',
  status: 'published',
  description: '韓系染髮',
  tags: [
    { id: 't1', name: '韓系' },
    { id: 't2', name: '霧面棕' },
  ],
  service: { id: 's1', name: '染髮', price: 3200, priceIsStarting: true },
  playbackUrl: 'https://video.example/w1.m3u8',
  createdAt: '2026-12-01T00:00:00Z',
  designer: { userId: 'u1', displayName: '小安' },
};

const renderInfo = async (overrides: Partial<Work> = {}, expanded = false) => {
  const props = {
    onToggleExpanded: jest.fn(),
    onOpenDesigner: jest.fn(),
    onContact: jest.fn(),
  };
  await render(<WorkInfo work={{ ...work, ...overrides }} expanded={expanded} bottomInset={20} {...props} />);
  return props;
};

describe('WorkInfo', () => {
  it('collapsed shows the name and a one-line description only', async () => {
    await renderInfo();

    expect(screen.getByText('小安')).toBeTruthy();
    expect(screen.getByLabelText('展開作品資訊').props.accessibilityState).toEqual({ expanded: false });
    expect(screen.getByText('韓系染髮').props.numberOfLines).toBe(1);
    expect(screen.queryByText('#韓系')).toBeNull();
    expect(screen.queryByText('染髮')).toBeNull();
    expect(screen.queryByText('聯繫設計師')).toBeNull();
  });

  it('collapsed shows the tags on one line when there is no description', async () => {
    await renderInfo({ description: '' });

    expect(screen.getByText('#韓系')).toBeTruthy();
    expect(screen.getByText('#霧面棕')).toBeTruthy();
  });

  it('toggles from the info area', async () => {
    const { onToggleExpanded } = await renderInfo();

    await fireEvent.press(screen.getByLabelText('展開作品資訊'));

    expect(onToggleExpanded).toHaveBeenCalledTimes(1);
  });

  it('expanded shows everything and the contact button', async () => {
    const { onContact } = await renderInfo({}, true);

    expect(screen.getByText('韓系染髮').props.numberOfLines).toBeUndefined();
    for (const text of ['#韓系', '#霧面棕', '小安 的這項服務', '染髮 · NT$ 3,200 起']) {
      expect(screen.getByText(text)).toBeTruthy();
    }
    expect(screen.getByLabelText('收合作品資訊').props.accessibilityState).toEqual({ expanded: true });

    await fireEvent.press(screen.getByRole('button', { name: '聯繫設計師' }));
    expect(onContact).toHaveBeenCalledTimes(1);
  });

  it('keeps the contact button outside the expand toggle', async () => {
    await renderInfo({}, true);

    const toggle = screen.getByLabelText('收合作品資訊');
    let node = screen.getByRole('button', { name: '聯繫設計師' }).parent;
    while (node) {
      expect(node).not.toBe(toggle);
      node = node.parent;
    }
  });

  it('expanded without a service has no card or contact button', async () => {
    await renderInfo({ service: undefined }, true);

    expect(screen.queryByText(/NT\$/)).toBeNull();
    expect(screen.queryByText('聯繫設計師')).toBeNull();
  });

  it('is not tappable with only a name', async () => {
    await renderInfo({ description: '', tags: [], service: undefined });

    expect(screen.queryByLabelText('展開作品資訊')).toBeNull();
    expect(screen.getByText('小安')).toBeTruthy();
  });

  it('opens the designer from the name without toggling', async () => {
    const { onOpenDesigner, onToggleExpanded } = await renderInfo();

    await fireEvent.press(screen.getByRole('button', { name: '小安' }));

    expect(onOpenDesigner).toHaveBeenCalledTimes(1);
    expect(onToggleExpanded).not.toHaveBeenCalled();
  });
});
