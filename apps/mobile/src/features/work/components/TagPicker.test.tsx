import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { act, fireEvent, render, screen, waitFor } from '@testing-library/react-native';
import { useState } from 'react';

import { TagPicker } from './TagPicker';

const json = (body: unknown) => new Response(JSON.stringify(body), { status: 200, headers: { 'Content-Type': 'application/json' } });

const popular = [
  { id: 't1', name: '層次剪', workCount: 40 },
  { id: 't2', name: '霧面棕', workCount: 12 },
];
const matching = [{ id: 't3', name: '剪裁', workCount: 7 }];

const originalFetch = global.fetch;
beforeEach(() => {
  global.fetch = jest.fn(async (url: RequestInfo | URL) => {
    const q = new URL(String(url)).searchParams.get('q') ?? '';
    return json({ items: q === '' ? popular : matching });
  }) as unknown as typeof fetch;
});
afterAll(() => {
  global.fetch = originalFetch;
});

const Harness = ({ initial = [], onChange }: { initial?: string[]; onChange?: (tags: string[]) => void }) => {
  const [tags, setTags] = useState(initial);
  return (
    <TagPicker
      value={tags}
      onChange={(next) => {
        setTags(next);
        onChange?.(next);
      }}
    />
  );
};

const renderPicker = async (props: Parameters<typeof Harness>[0] = {}) => {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false, gcTime: Infinity } } });
  await render(
    <QueryClientProvider client={client}>
      <Harness {...props} />
    </QueryClientProvider>,
  );
};

const requestedQueries = () => jest.mocked(global.fetch).mock.calls.map(([url]) => new URL(String(url)).searchParams.get('q'));
const input = () => screen.getByLabelText('風格標籤');

describe('TagPicker', () => {
  it('shows the most used tags before anything is typed', async () => {
    await renderPicker();
    expect(await screen.findByText('層次剪')).toBeTruthy();
    expect(screen.getByText('40 個作品')).toBeTruthy();
    expect(screen.getByText('霧面棕')).toBeTruthy();
    expect(requestedQueries()).toEqual([null]);
    expect(screen.queryByText(/^新增/)).toBeNull();
  });

  it('shows matching tags with their usage and an add option last', async () => {
    await renderPicker();
    await fireEvent.changeText(input(), '剪');
    expect(await screen.findByText('剪裁')).toBeTruthy();
    expect(screen.getByText('7 個作品')).toBeTruthy();
    expect(screen.getByText('新增「剪」')).toBeTruthy();
    expect(requestedQueries()).toContain('剪');
  });

  it('selects a suggestion, clears the input and lets it be removed', async () => {
    const onChange = jest.fn();
    await renderPicker({ onChange });
    await fireEvent.press(await screen.findByRole('button', { name: /層次剪/ }));
    expect(onChange).toHaveBeenLastCalledWith(['層次剪']);
    expect(screen.getByText('已選 1 個，最多 5 個')).toBeTruthy();
    await fireEvent.press(screen.getByRole('button', { name: '移除 層次剪' }));
    expect(onChange).toHaveBeenLastCalledWith([]);
    expect(screen.getByText('已選 0 個，最多 5 個')).toBeTruthy();
  });

  it('adds the typed text as a new tag', async () => {
    const onChange = jest.fn();
    await renderPicker({ onChange });
    await fireEvent.changeText(input(), '剪');
    await fireEvent.press(await screen.findByRole('button', { name: '新增「剪」' }));
    expect(onChange).toHaveBeenLastCalledWith(['剪']);
    expect(input().props.value).toBe('');
  });

  it('adds the typed text on submit', async () => {
    const onChange = jest.fn();
    await renderPicker({ onChange });
    await fireEvent.changeText(input(), '短髮');
    await fireEvent(input(), 'submitEditing');
    expect(onChange).toHaveBeenLastCalledWith(['短髮']);
  });

  it('keeps what was typed but searches and adds without # and spaces', async () => {
    const onChange = jest.fn();
    await renderPicker({ onChange });
    await fireEvent.changeText(input(), '#剪 a#b');
    expect(input().props.value).toBe('#剪 a#b');
    await waitFor(() => expect(requestedQueries()).toContain('剪ab'));
    await fireEvent.press(screen.getByRole('button', { name: '新增「剪ab」' }));
    expect(onChange).toHaveBeenLastCalledWith(['剪ab']);
  });

  it('waits 300ms after the last keystroke before searching', async () => {
    jest.useFakeTimers();
    try {
      await renderPicker();
      await fireEvent.changeText(input(), '剪');
      await fireEvent.changeText(input(), '剪髮');
      await act(async () => jest.advanceTimersByTime(299));
      expect(requestedQueries()).toEqual([null]);
      await act(async () => jest.advanceTimersByTime(1));
      expect(requestedQueries()).toEqual([null, '剪髮']);
    } finally {
      jest.useRealTimers();
    }
  });

  it('does not offer a tag that is already selected', async () => {
    await renderPicker({ initial: ['層次剪'] });
    await screen.findByText('霧面棕');
    expect(screen.queryByRole('button', { name: /^層次剪/ })).toBeNull();
    await fireEvent.changeText(input(), '層次剪');
    expect(screen.queryByText('新增「層次剪」')).toBeNull();
  });

  it('stops accepting tags at 5', async () => {
    await renderPicker({ initial: ['a', 'b', 'c', 'd', 'e'] });
    expect(screen.getByText('已選 5 個，最多 5 個')).toBeTruthy();
    expect(input().props.editable).toBe(false);
    expect(screen.queryByText('霧面棕')).toBeNull();
  });
});
