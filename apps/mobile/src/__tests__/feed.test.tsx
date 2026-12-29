import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { fireEvent, render, screen, waitFor } from '@testing-library/react-native';

import FeedScreen from '@/app/(app)/(tabs)/index';

const mockRouter = { push: jest.fn() };
jest.mock('expo-router/js-tabs', () => ({ useBottomTabBarHeight: () => 0 }));
jest.mock('expo-router', () => ({ useRouter: () => mockRouter, useIsFocused: () => true }));
jest.mock('react-native-safe-area-context', () => require('react-native-safe-area-context/jest/mock').default);
jest.mock('expo-video', () => {
  const { View } = require('react-native');
  const player = { play: jest.fn(), pause: jest.fn(), replaceAsync: jest.fn(() => Promise.resolve()), loop: false, currentTime: 0 };
  return { useVideoPlayer: () => player, VideoView: () => <View testID="video" /> };
});
jest.mock('expo-linear-gradient', () => ({ LinearGradient: () => null }));
jest.mock('expo', () => ({ useEvent: () => ({ status: 'readyToPlay' }) }));
jest.mock('expo-image', () => {
  const { View } = require('react-native');
  return { Image: () => <View testID="feed-cover" /> };
});

const mockGetFeed = jest.fn();
jest.mock('@/api/gen/endpoints/feed/feed', () => ({
  getFeed: (...args: unknown[]) => mockGetFeed(...args),
  getGetFeedQueryKey: () => ['/v1/feed'],
}));

const first = {
  id: 'w1',
  status: 'published',
  description: '韓系染髮',
  tags: [],
  service: { id: 's1', name: '染髮', price: 3200, priceIsStarting: true },
  playbackUrl: 'https://video.example/w1.m3u8',
  createdAt: '2026-12-01T00:00:00Z',
  designer: { userId: 'u9', displayName: '小安' },
};

const renderFeed = async () => {
  mockGetFeed.mockResolvedValue({ status: 200, data: { items: [first] } });
  await render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
      <FeedScreen />
    </QueryClientProvider>,
  );
  await fireEvent(screen.getByTestId('feed-pager'), 'layout', { nativeEvent: { layout: { x: 0, y: 0, width: 400, height: 800 } } });
  await waitFor(() => expect(screen.getByText('小安')).toBeTruthy());
};

beforeEach(() => jest.clearAllMocks());

describe('feed screen', () => {
  it('shows the designer of the first work', async () => {
    await renderFeed();

    expect(screen.getByText('小安')).toBeTruthy();
    expect(screen.getByText('Morrow')).toBeTruthy();
  });

  it('opens the designer page from the contact button once expanded', async () => {
    await renderFeed();
    await fireEvent.press(screen.getByLabelText('展開作品資訊'));

    await fireEvent.press(screen.getByRole('button', { name: '聯繫設計師' }));

    expect(mockRouter.push).toHaveBeenCalledWith('/designers/u9');
  });

  it('opens the designer page from the name', async () => {
    await renderFeed();

    await fireEvent.press(screen.getByRole('button', { name: '小安' }));

    expect(mockRouter.push).toHaveBeenCalledWith('/designers/u9');
  });
});
