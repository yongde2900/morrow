import { act, fireEvent, render, screen } from '@testing-library/react-native';
import { AppState, Pressable, Text } from 'react-native';

import type { Work } from '@/api/gen/models';

import { FeedPager } from './FeedPager';

jest.mock('react-native-safe-area-context', () => require('react-native-safe-area-context/jest/mock').default);

const mockSource = jest.fn();
const mockUsePlayerPool = jest.fn();
jest.mock('../hooks/usePlayerPool', () => ({ usePlayerPool: (...args: unknown[]) => mockUsePlayerPool(...args) }));
const mockUseCoverPrefetch = jest.fn();
jest.mock('../hooks/useCoverPrefetch', () => ({ useCoverPrefetch: (...args: unknown[]) => mockUseCoverPrefetch(...args) }));
jest.mock('./FeedItem', () => {
  const { Pressable, Text, View } = require('react-native');
  return {
    FeedItem: ({ work, onTogglePlay, overlay }: { work: { id: string }; onTogglePlay: () => void; overlay: unknown }) => (
      <View>
        <Pressable accessibilityLabel={`toggle-${work.id}`} onPress={onTogglePlay}>
          <Text>{work.id}</Text>
        </Pressable>
        {overlay as never}
      </View>
    ),
  };
});

const work = (id: string): Work => ({
  id,
  status: 'published',
  description: '',
  tags: [],
  createdAt: '2026-12-01T00:00:00Z',
  designer: { userId: 'u1', displayName: '小安' },
});
const works = (n: number) => Array.from({ length: n }, (_, i) => work(`w${i}`));

const feed = (overrides: object = {}) => ({
  works: works(30),
  fetchNextPage: jest.fn(),
  hasNextPage: true,
  isFetchingNextPage: false,
  isLoading: false,
  isError: false,
  refetch: jest.fn(),
  ...overrides,
});

const renderOverlay = jest.fn((w: Work, state: { expanded: boolean; onToggleExpanded: () => void }) => (
  <Pressable accessibilityLabel={`expand-${w.id}`} onPress={state.onToggleExpanded}>
    <Text>{`${w.id}:${state.expanded}`}</Text>
  </Pressable>
));

const renderPager = async (active = true, initialIndex?: number) => {
  const view = await render(
    <FeedPager source={mockSource()} initialIndex={initialIndex} active={active} bottomInset={49} renderOverlay={renderOverlay} />,
  );
  await fireEvent(screen.getByTestId('feed-pager'), 'layout', { nativeEvent: { layout: { x: 0, y: 0, width: 400, height: 800 } } });
  return view;
};

const settle = (y: number) =>
  fireEvent(screen.getByTestId('feed-list'), 'momentumScrollEnd', { nativeEvent: { contentOffset: { x: 0, y } } });

const lastPool = () => mockUsePlayerPool.mock.calls[mockUsePlayerPool.mock.calls.length - 1] as [Work[], number, number, number | null];

let appStateListener: (state: string) => void;
beforeEach(() => {
  jest.clearAllMocks();
  mockSource.mockReturnValue(feed());
  mockUsePlayerPool.mockReturnValue({ playerFor: () => null });
  jest.spyOn(AppState, 'addEventListener').mockImplementation((_type, listener) => {
    appStateListener = listener as (state: string) => void;
    return { remove: jest.fn() };
  });
  Object.defineProperty(AppState, 'currentState', { value: 'active', configurable: true });
});

describe('FeedPager', () => {
  it('shows the works of the source it is given', async () => {
    mockSource.mockReturnValue(feed({ works: [work('a'), work('b')] }));
    await renderPager();

    expect(screen.getByText('a')).toBeTruthy();
  });

  it('starts at initialIndex: window, playing work and cover prefetch all begin there', async () => {
    await renderPager(true, 3);

    for (const call of mockUsePlayerPool.mock.calls) expect(call.slice(1)).toEqual([3, 3, 3]);
    expect(mockUsePlayerPool.mock.calls.some((call) => call[3] === 0)).toBe(false);
    expect(mockUseCoverPrefetch).toHaveBeenLastCalledWith(expect.any(Array), 3);
    for (const call of mockUseCoverPrefetch.mock.calls) expect(call[1]).toBe(3);
  });

  it('scrolls the list to the cell of initialIndex without rendering from the top', async () => {
    await renderPager(true, 3);

    const list = screen.getByTestId('feed-list');
    expect(list.props.initialScrollIndex).toBe(3);
    expect(list.props.contentOffset).toEqual({ x: 0, y: 2400 });
    expect(list.props.getItemLayout(null, 3)).toEqual({ length: 800, offset: 2400, index: 3 });
  });

  it('does not fetch another page for the starting index until the user moves', async () => {
    const value = feed({ works: works(5) });
    mockSource.mockReturnValue(value);
    await renderPager(true, 4);
    await fireEvent.scroll(screen.getByTestId('feed-list'), { nativeEvent: { contentOffset: { x: 0, y: 4 * 800 + 10 } } });

    expect(value.fetchNextPage).not.toHaveBeenCalled();
  });

  it('pages one video at a time using the measured height', async () => {
    await renderPager();

    const list = screen.getByTestId('feed-list');
    expect(list.props.snapToInterval).toBe(800);
    expect(list.props.disableIntervalMomentum).toBe(true);
  });

  it('does not scroll to the top when the status bar is tapped', async () => {
    await renderPager();

    expect(screen.getByTestId('feed-list').props.scrollsToTop).toBe(false);
  });

  it('renders nothing until it is measured', async () => {
    await render(<FeedPager source={mockSource()} active bottomInset={49} renderOverlay={renderOverlay} />);

    expect(screen.queryByTestId('feed-list')).toBeNull();
  });

  it('changes current only when the momentum ends, not while dragging', async () => {
    await renderPager();
    expect(lastPool()[2]).toBe(0);

    await fireEvent.scroll(screen.getByTestId('feed-list'), { nativeEvent: { contentOffset: { x: 0, y: 900 } } });
    expect(lastPool()[2]).toBe(0);

    await settle(1600);
    expect(lastPool()[2]).toBe(2);
  });

  it('moves the player window with the on-screen work, before the momentum ends', async () => {
    await renderPager();
    const scroll = (y: number) =>
      fireEvent.scroll(screen.getByTestId('feed-list'), { nativeEvent: { contentOffset: { x: 0, y } } });

    for (const page of [1, 2, 3]) {
      await scroll(page * 800);
      expect(lastPool()[1]).toBe(page);
      expect(lastPool()[2]).toBe(0);
    }
  });

  it('prefetches covers from the on-screen work', async () => {
    await renderPager();
    await fireEvent.scroll(screen.getByTestId('feed-list'), { nativeEvent: { contentOffset: { x: 0, y: 2 * 800 } } });
    expect(mockUseCoverPrefetch).toHaveBeenLastCalledWith(expect.any(Array), 2);
  });

  it('fetches the next page as soon as the on-screen work nears the end, without a settle', async () => {
    const value = feed();
    mockSource.mockReturnValue(value);
    await renderPager();
    const scroll = (y: number) =>
      fireEvent.scroll(screen.getByTestId('feed-list'), { nativeEvent: { contentOffset: { x: 0, y } } });

    await scroll(24 * 800);
    expect(value.fetchNextPage).not.toHaveBeenCalled();

    await scroll(25 * 800);
    expect(value.fetchNextPage).toHaveBeenCalledTimes(1);

    // Same page, more scroll events: no repeat while the index has not changed.
    await scroll(25 * 800 + 100);
    await scroll(25 * 800 + 200);
    expect(value.fetchNextPage).toHaveBeenCalledTimes(1);

    // A failed load does not loop: the next call only comes from another index change.
    await scroll(26 * 800);
    expect(value.fetchNextPage).toHaveBeenCalledTimes(2);
  });

  it('plays the on-screen work as soon as it takes over, before the momentum ends', async () => {
    await renderPager();
    const scroll = (y: number) =>
      fireEvent.scroll(screen.getByTestId('feed-list'), { nativeEvent: { contentOffset: { x: 0, y } } });
    expect(lastPool()[2]).toBe(0);
    expect(lastPool()[3]).toBe(0);

    await scroll(300);
    expect(lastPool()[3]).toBe(0);

    await scroll(400);
    expect(lastPool()[2]).toBe(0);
    expect(lastPool()[3]).toBe(1);

    await scroll(0);
    expect(lastPool()[3]).toBe(0);
  });

  it('keeps the player window still while the offset wiggles around half a page', async () => {
    await renderPager();
    const scroll = (pages: number) =>
      fireEvent.scroll(screen.getByTestId('feed-list'), { nativeEvent: { contentOffset: { x: 0, y: pages * 800 } } });
    const windowAt = () => lastPool()[1];

    for (const pages of [0.55, 0.45, 0.55, 0.49, 0.58]) {
      await scroll(pages);
      expect(windowAt()).toBe(0);
    }
    await scroll(0.65); // past 0.6: the window moves
    expect(windowAt()).toBe(1);
    for (const pages of [0.55, 0.45, 0.41, 0.5]) {
      await scroll(pages);
      expect(windowAt()).toBe(1);
    }
    await scroll(0.35); // below 0.4: back
    expect(windowAt()).toBe(0);
  });

  it('plays the on-screen work at the halfway point even though the window has not moved', async () => {
    await renderPager();
    await fireEvent.scroll(screen.getByTestId('feed-list'), { nativeEvent: { contentOffset: { x: 0, y: 0.55 * 800 } } });
    expect(lastPool()[1]).toBe(0);
    expect(lastPool()[3]).toBe(1);
  });

  it('does not fetch again when a zero-velocity drag end settles on the index that already fetched', async () => {
    const value = feed();
    mockSource.mockReturnValue(value);
    await renderPager();
    const list = () => screen.getByTestId('feed-list');

    await fireEvent.scroll(list(), { nativeEvent: { contentOffset: { x: 0, y: 25 * 800 } } });
    expect(value.fetchNextPage).toHaveBeenCalledTimes(1);
    await fireEvent(list(), 'scrollEndDrag', {
      nativeEvent: { contentOffset: { x: 0, y: 25 * 800 }, velocity: { x: 0, y: 0 } },
    });
    expect(lastPool()[2]).toBe(25); // it did settle
    expect(value.fetchNextPage).toHaveBeenCalledTimes(1);
  });

  it('settles when a drag ends on a page with no momentum', async () => {
    await renderPager();
    const endDrag = (y: number, velocity?: { x: number; y: number }) =>
      fireEvent(screen.getByTestId('feed-list'), 'scrollEndDrag', { nativeEvent: { contentOffset: { x: 0, y }, velocity } });

    await fireEvent.scroll(screen.getByTestId('feed-list'), { nativeEvent: { contentOffset: { x: 0, y: 800 } } });
    expect(lastPool()[2]).toBe(0);
    expect(lastPool()[3]).toBe(1);

    await endDrag(800, { x: 0, y: 0 });
    expect(lastPool()[2]).toBe(1);
    expect(lastPool()[3]).toBe(1);

    // 還有速度時等 momentum 結束再決定。
    await endDrag(1600, { x: 0, y: 1.2 });
    expect(lastPool()[2]).toBe(1);
  });

  it('keeps playing the first work while overscrolled above it', async () => {
    await renderPager();

    await fireEvent.scroll(screen.getByTestId('feed-list'), { nativeEvent: { contentOffset: { x: 0, y: -480 } } });

    expect(lastPool()[3]).toBe(0);
  });

  it('pauses when the tab is not active and when the app goes to the background', async () => {
    const { rerender } = await renderPager();
    expect(lastPool()[3]).toBe(0);

    await rerender(<FeedPager source={mockSource()} active={false} bottomInset={49} renderOverlay={renderOverlay} />);
    expect(lastPool()[3]).toBeNull();

    await rerender(<FeedPager source={mockSource()} active bottomInset={49} renderOverlay={renderOverlay} />);
    expect(lastPool()[3]).toBe(0);

    await act(async () => appStateListener('background'));
    expect(lastPool()[3]).toBeNull();

    await act(async () => appStateListener('active'));
    expect(lastPool()[3]).toBe(0);
  });

  it('starts paused when the app is already in the background', async () => {
    Object.defineProperty(AppState, 'currentState', { value: 'background', configurable: true });
    await renderPager();

    expect(lastPool()[3]).toBeNull();
  });

  it('pauses on a tap and plays again once current changes', async () => {
    await renderPager();

    await fireEvent.press(screen.getByLabelText('toggle-w0'));
    expect(lastPool()[3]).toBeNull();

    await fireEvent.press(screen.getByLabelText('toggle-w0'));
    expect(lastPool()[3]).toBe(0);

    await fireEvent.press(screen.getByLabelText('toggle-w0'));
    await settle(800);
    expect(lastPool()[3]).toBe(1);
  });

  it('fetches the next page when settling on the fifth video from the end', async () => {
    const value = feed();
    mockSource.mockReturnValue(value);
    await renderPager();

    await settle(24 * 800);
    expect(value.fetchNextPage).not.toHaveBeenCalled();

    await settle(25 * 800);
    expect(value.fetchNextPage).toHaveBeenCalledTimes(1);
  });

  it('tries again when settling on the last cell after a failed fetch', async () => {
    const value = feed();
    mockSource.mockReturnValue(value);
    await renderPager();

    await settle(25 * 800);
    await settle(30 * 800);

    expect(value.fetchNextPage).toHaveBeenCalledTimes(2);
  });

  it('does not fetch while a page is loading or when there is none', async () => {
    const value = feed({ isFetchingNextPage: true });
    mockSource.mockReturnValue(value);
    await renderPager();
    await settle(26 * 800);
    expect(value.fetchNextPage).not.toHaveBeenCalled();
  });

  it('ends with a message when there is no next page', async () => {
    mockSource.mockReturnValue(feed({ works: works(1), hasNextPage: false }));
    await renderPager();

    expect(screen.getByText('沒有更多影片了')).toBeTruthy();
  });

  it('ends with a spinner while more may come', async () => {
    mockSource.mockReturnValue(feed({ works: works(1), hasNextPage: true }));
    await renderPager();

    expect(screen.getByTestId('feed-end-loading')).toBeTruthy();
    expect(screen.queryByText('沒有更多影片了')).toBeNull();
  });

  it('shows the empty state', async () => {
    mockSource.mockReturnValue(feed({ works: [], hasNextPage: false }));
    await renderPager();

    expect(screen.getByText('還沒有影片，晚點再來看看')).toBeTruthy();
  });

  it('shows a spinner while loading the first page', async () => {
    mockSource.mockReturnValue(feed({ works: [], isLoading: true }));
    await renderPager();

    expect(screen.getByTestId('feed-end-loading')).toBeTruthy();
    expect(screen.queryByText('還沒有影片，晚點再來看看')).toBeNull();
  });

  it('shows the error and retries', async () => {
    const value = feed({ works: [], isError: true });
    mockSource.mockReturnValue(value);
    await renderPager();

    expect(screen.getByText('影片載入失敗')).toBeTruthy();
    await fireEvent.press(screen.getByRole('button', { name: '重試' }));

    expect(value.refetch).toHaveBeenCalledTimes(1);
  });

  it('shows the header over the feed but not over the error screen', async () => {
    const { rerender } = await render(<FeedPager source={mockSource()} active bottomInset={49} header={<Text>brand</Text>} renderOverlay={renderOverlay} />);
    await fireEvent(screen.getByTestId('feed-pager'), 'layout', { nativeEvent: { layout: { x: 0, y: 0, width: 400, height: 800 } } });
    expect(screen.getByText('brand')).toBeTruthy();

    mockSource.mockReturnValue(feed({ works: [], isError: true }));
    await rerender(<FeedPager source={mockSource()} active bottomInset={49} header={<Text>brand</Text>} renderOverlay={renderOverlay} />);
    expect(screen.queryByText('brand')).toBeNull();
  });

  it('tells the overlay whether the current video is expanded, and collapses on a new current', async () => {
    await renderPager();
    expect(screen.getByText('w0:false')).toBeTruthy();

    await fireEvent.press(screen.getByLabelText('expand-w0'));
    expect(screen.getByText('w0:true')).toBeTruthy();
    expect(screen.getByText('w1:false')).toBeTruthy();

    await settle(800);
    expect(screen.getByText('w0:false')).toBeTruthy();
    expect(screen.getByText('w1:false')).toBeTruthy();
  });
});
