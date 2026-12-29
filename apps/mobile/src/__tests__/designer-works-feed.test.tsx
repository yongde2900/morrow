import { fireEvent, render, screen } from '@testing-library/react-native';
import type { ReactNode } from 'react';

import WorksFeedPage from '@/app/(app)/designers/[id]/works';
import type { Work } from '@/api/gen/models';

const mockRouter = { push: jest.fn(), replace: jest.fn(), back: jest.fn(), canGoBack: jest.fn() };
let mockFocused = true;
let mockParams: { id: string; start?: string } = { id: 'u1', start: 'w3' };
jest.mock('expo-router', () => ({
  useRouter: () => mockRouter,
  useIsFocused: () => mockFocused,
  useLocalSearchParams: () => mockParams,
}));
jest.mock('react-native-safe-area-context', () => require('react-native-safe-area-context/jest/mock').default);
jest.mock('expo-linear-gradient', () => ({ LinearGradient: () => null }));

const mockUseWorkList = jest.fn();
jest.mock('@/features/work/hooks/useWorkList', () => ({ useWorkList: (...args: unknown[]) => mockUseWorkList(...args) }));
const mockUseCurrentUser = jest.fn();
jest.mock('@/features/auth/hooks/useAuthActions', () => ({ useCurrentUser: () => mockUseCurrentUser() }));

// 換掉 FeedPager：收下頁面傳的 props，並把第一支的 header 和下方資訊畫出來。
let pagerProps: Record<string, any>;
jest.mock('@/features/feed/components/FeedPager', () => {
  const { View } = require('react-native');
  return {
    FeedPager: (props: Record<string, any>) => {
      pagerProps = props;
      const first = props.source.works[0];
      return (
        <View>
          {props.header}
          {first
            ? props.renderOverlay(first, { expanded: true, onToggleExpanded: () => {}, bottomInset: props.bottomInset })
            : (null as ReactNode)}
        </View>
      );
    },
  };
});

const work = (id: string, status: Work['status'] = 'published'): Work => ({
  id,
  status,
  description: '',
  tags: [],
  createdAt: '2026-12-01T00:00:00Z',
  designer: { userId: 'u1', displayName: '小安' },
  service: { id: 's1', name: '染髮', price: 3200, priceIsStarting: true },
});

const list = (works: Work[], overrides: object = {}) => ({
  works,
  fetchNextPage: jest.fn(),
  hasNextPage: false,
  isFetchingNextPage: false,
  isFetchNextPageError: false,
  isLoading: false,
  ...overrides,
});

beforeEach(() => {
  jest.clearAllMocks();
  mockFocused = true;
  mockParams = { id: 'u1', start: 'w3' };
  mockRouter.canGoBack.mockReturnValue(true);
  mockUseCurrentUser.mockReturnValue({ user: { id: 'u2' }, isLoading: false });
  mockUseWorkList.mockReturnValue(list([work('w1'), work('w2'), work('w3'), work('w4')]));
});

describe('designer works feed page', () => {
  it('starts at the work that was tapped', async () => {
    await render(<WorksFeedPage />);

    expect(pagerProps.initialIndex).toBe(2);
    expect(pagerProps.source.works.map((w: Work) => w.id)).toEqual(['w1', 'w2', 'w3', 'w4']);
    expect(mockRouter.replace).not.toHaveBeenCalled();
  });

  it('only puts published works in the feed and counts the start among them', async () => {
    mockUseCurrentUser.mockReturnValue({ user: { id: 'u1' }, isLoading: false });
    mockUseWorkList.mockReturnValue(list([work('w1', 'processing'), work('w2', 'failed'), work('w3'), work('w5', 'hidden'), work('w4')]));
    await render(<WorksFeedPage />);

    expect(mockUseWorkList).toHaveBeenCalledWith('u1', true, true);
    expect(pagerProps.source.works.map((w: Work) => w.id)).toEqual(['w3', 'w4']);
    expect(pagerProps.initialIndex).toBe(0);
  });

  it('passes paging through and never reports an error', async () => {
    const value = list([work('w3')], { hasNextPage: true, isFetchingNextPage: true });
    mockUseWorkList.mockReturnValue(value);
    await render(<WorksFeedPage />);

    const { source } = pagerProps;
    expect(source.hasNextPage).toBe(true);
    expect(source.isFetchingNextPage).toBe(true);
    expect(source.isLoading).toBe(false);
    expect(source.isError).toBe(false);
    source.fetchNextPage();
    expect(value.fetchNextPage).toHaveBeenCalled();
    expect(() => source.refetch()).not.toThrow();
  });

  it('leaves the bottom inset to the safe area plus 8', async () => {
    await render(<WorksFeedPage />);

    // The safe-area mock reports zero insets.
    expect(pagerProps.bottomInset).toBe(8);
  });

  it('has a back button that goes back', async () => {
    await render(<WorksFeedPage />);

    await fireEvent.press(screen.getByRole('button', { name: '返回' }));

    expect(mockRouter.back).toHaveBeenCalled();
  });

  it('goes back to the designer page from the name and the contact button', async () => {
    await render(<WorksFeedPage />);

    await fireEvent.press(screen.getByRole('button', { name: '小安' }));
    await fireEvent.press(screen.getByRole('button', { name: '聯繫設計師' }));

    expect(mockRouter.back).toHaveBeenCalledTimes(2);
    expect(mockRouter.push).not.toHaveBeenCalled();
  });

  it('replaces with the designer page when it cannot go back', async () => {
    mockRouter.canGoBack.mockReturnValue(false);
    await render(<WorksFeedPage />);

    await fireEvent.press(screen.getByRole('button', { name: '小安' }));
    await fireEvent.press(screen.getByRole('button', { name: '返回' }));

    expect(mockRouter.replace).toHaveBeenCalledTimes(2);
    expect(mockRouter.replace).toHaveBeenCalledWith('/designers/u1');
  });

  it('opens the single work page when the list is loaded and the start is not in it', async () => {
    mockParams = { id: 'u1', start: 'gone' };
    await render(<WorksFeedPage />);

    expect(mockRouter.replace).toHaveBeenCalledWith('/works/gone');
    expect(screen.queryByTestId('feed-end-loading')).toBeTruthy();
  });

  it('keeps loading pages while the start is not found and there are more', async () => {
    mockParams = { id: 'u1', start: 'w9' };
    const value = list([work('w1')], { hasNextPage: true });
    mockUseWorkList.mockReturnValue(value);
    await render(<WorksFeedPage />);

    expect(value.fetchNextPage).toHaveBeenCalled();
    expect(mockRouter.replace).not.toHaveBeenCalled();
    expect(screen.getByTestId('feed-end-loading')).toBeTruthy();
  });

  it('opens the single work page when loading the next page fails while the start is missing', async () => {
    mockParams = { id: 'u1', start: 'w9' };
    const value = list([work('w1')], { hasNextPage: true, isFetchNextPageError: true });
    mockUseWorkList.mockReturnValue(value);
    await render(<WorksFeedPage />);

    expect(mockRouter.replace).toHaveBeenCalledWith('/works/w9');
    expect(value.fetchNextPage).not.toHaveBeenCalled();
  });

  it('shows the loading state with a back button until the list arrives', async () => {
    mockUseWorkList.mockReturnValue(list([], { isLoading: true }));
    await render(<WorksFeedPage />);

    expect(screen.getByTestId('feed-end-loading')).toBeTruthy();
    expect(screen.getByRole('button', { name: '返回' })).toBeTruthy();
    expect(mockRouter.replace).not.toHaveBeenCalled();
  });

  it('waits for the user before deciding anything', async () => {
    mockUseCurrentUser.mockReturnValue({ user: undefined, isLoading: true });
    mockUseWorkList.mockReturnValue(list([]));
    await render(<WorksFeedPage />);

    expect(mockUseWorkList).toHaveBeenCalledWith('u1', false, false);
    expect(mockRouter.replace).not.toHaveBeenCalled();
    expect(screen.getByTestId('feed-end-loading')).toBeTruthy();
  });

  it('plays only while the page has focus', async () => {
    const { rerender } = await render(<WorksFeedPage />);
    expect(pagerProps.active).toBe(true);

    mockFocused = false;
    await rerender(<WorksFeedPage />);
    expect(pagerProps.active).toBe(false);
  });

  it('keeps the starting position when the list changes afterwards', async () => {
    const { rerender } = await render(<WorksFeedPage />);

    mockUseWorkList.mockReturnValue(list([work('w1'), work('w2'), work('w4')]));
    await rerender(<WorksFeedPage />);

    expect(pagerProps.initialIndex).toBe(2);
    expect(mockRouter.replace).not.toHaveBeenCalled();
  });
});
