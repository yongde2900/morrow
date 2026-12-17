import { act, fireEvent, render, screen } from '@testing-library/react-native';
import { Animated, StyleSheet, Text } from 'react-native';

import type { Work } from '@/api/gen/models';

import { FeedItem } from './FeedItem';

let mockStatus = 'readyToPlay';
let mockOnFirstFrame: (() => void) | undefined;

jest.mock('expo', () => ({ useEvent: () => ({ status: mockStatus }) }));
jest.mock('expo-image', () => {
  const { View } = require('react-native');
  return { Image: (props: object) => <View testID="feed-cover" {...props} /> };
});
jest.mock('expo-video', () => {
  const { View } = require('react-native');
  return {
    VideoView: (props: { onFirstFrameRender?: () => void }) => {
      mockOnFirstFrame = props.onFirstFrameRender;
      return <View testID="video-view" {...props} />;
    },
  };
});

const work = (id: string): Work => ({
  id,
  status: 'published',
  description: '',
  tags: [],
  coverUrl: `https://img.example/${id}.jpg`,
  playbackUrl: `https://video.example/${id}.m3u8`,
  createdAt: '2026-12-01T00:00:00Z',
  designer: { userId: 'u1', displayName: '小安' },
});

const player = {} as never;

const props = { height: 800, isCurrent: true, onTogglePlay: jest.fn(), overlay: <Text>overlay</Text> };

const opacityOf = (id: string) => StyleSheet.flatten(screen.getByTestId(id).props.style).opacity;

beforeEach(() => {
  jest.useFakeTimers();
  mockStatus = 'readyToPlay';
  mockOnFirstFrame = undefined;
  props.onTogglePlay.mockClear();
});
afterEach(() => jest.useRealTimers());

describe('FeedItem', () => {
  it('shows the cover and no video without a player', async () => {
    await render(<FeedItem {...props} work={work('w1')} player={null} />);

    expect(screen.getByTestId('feed-cover')).toBeTruthy();
    expect(screen.queryByTestId('video')).toBeNull();
    expect(screen.getByText('overlay')).toBeTruthy();
  });

  it('keeps the video transparent until the first frame, then fades it in', async () => {
    await render(<FeedItem {...props} work={work('w1')} player={player} />);
    expect(opacityOf('video')).toBe(0);

    const timing = jest.spyOn(Animated, 'timing');
    await act(async () => {
      mockOnFirstFrame?.();
      jest.advanceTimersByTime(250);
    });

    expect(timing).toHaveBeenCalledWith(expect.anything(), { toValue: 1, duration: 200, useNativeDriver: true });
    timing.mockRestore();
  });

  it('goes back to the cover when the video fails after the first frame', async () => {
    const { rerender } = await render(<FeedItem {...props} work={work('w1')} player={player} />);
    await act(async () => {
      mockOnFirstFrame?.();
    });

    mockStatus = 'error';
    await rerender(<FeedItem {...props} work={work('w1')} player={player} />);

    expect(opacityOf('video')).toBe(0);
    expect(screen.getByText('影片暫時無法播放')).toBeTruthy();
  });

  it('drops a stale error when the player changes', async () => {
    mockStatus = 'error';
    const { rerender } = await render(<FeedItem {...props} work={work('w1')} player={player} />);
    expect(screen.getByText('影片暫時無法播放')).toBeTruthy();

    mockStatus = 'readyToPlay';
    await rerender(<FeedItem {...props} work={work('w1')} player={{} as never} />);

    expect(screen.queryByText('影片暫時無法播放')).toBeNull();
  });

  it('goes back to the cover when the work changes', async () => {
    const { rerender } = await render(<FeedItem {...props} work={work('w1')} player={player} />);

    await rerender(<FeedItem {...props} work={work('w2')} player={player} />);

    expect(opacityOf('video')).toBe(0);
  });

  it('says the video cannot play on an error status, keeping the cover', async () => {
    mockStatus = 'error';
    await render(<FeedItem {...props} work={work('w1')} player={player} />);

    expect(screen.getByText('影片暫時無法播放')).toBeTruthy();
    expect(screen.getByTestId('feed-cover')).toBeTruthy();
  });

  it('does not show the error on a work that is not current', async () => {
    mockStatus = 'error';
    await render(<FeedItem {...props} isCurrent={false} work={work('w1')} player={player} />);

    expect(screen.queryByText('影片暫時無法播放')).toBeNull();
  });

  it('toggles play on a tap', async () => {
    await render(<FeedItem {...props} work={work('w1')} player={player} />);

    await fireEvent.press(screen.getByRole('button', { name: '播放或暫停' }));

    expect(props.onTogglePlay).toHaveBeenCalledTimes(1);
  });
});
