import { act, fireEvent, render, screen } from '@testing-library/react-native';
import { Animated, StyleSheet, Text } from 'react-native';

import type { Work } from '@/api/gen/models';

import { FeedItem } from './FeedItem';

let mockStatusOverride: string | undefined;
let mockOnFirstFrame: (() => void) | undefined;
let mockVideoMounts = 0;

// 和真的 useEvent 一樣：狀態存在掛載的元件裡，初始值取自傳入的 player；
// 不重新掛載，換了 player 狀態也不會跟著換。
jest.mock('expo', () => {
  const { useState } = require('react');
  return {
    useEvent: (_player: unknown, _event: string, initial: { status: string }) => {
      const [state] = useState(initial);
      return { status: mockStatusOverride ?? state.status };
    },
  };
});
jest.mock('expo-image', () => {
  const { View } = require('react-native');
  return { Image: (props: object) => <View testID="feed-cover" {...props} /> };
});
jest.mock('expo-video', () => {
  const { View } = require('react-native');
  const { useEffect } = require('react');
  return {
    VideoView: (props: { onFirstFrameRender?: () => void }) => {
      useEffect(() => {
        mockVideoMounts += 1;
      }, []);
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

const player = { status: 'readyToPlay' } as never;
const failingPlayer = { status: 'error' } as never;

const props = { height: 800, isCurrent: true, onTogglePlay: jest.fn(), overlay: <Text>overlay</Text> };

const opacityOf = (id: string) => StyleSheet.flatten(screen.getByTestId(id).props.style).opacity;

beforeEach(() => {
  jest.useFakeTimers();
  mockStatusOverride = undefined;
  mockOnFirstFrame = undefined;
  mockVideoMounts = 0;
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

    mockStatusOverride = 'error';
    await rerender(<FeedItem {...props} work={work('w1')} player={player} />);

    expect(opacityOf('video')).toBe(0);
    expect(screen.getByText('影片暫時無法播放')).toBeTruthy();
  });

  it('drops a stale error when the player changes', async () => {
    const { rerender } = await render(<FeedItem {...props} work={work('w1')} player={failingPlayer} />);
    expect(screen.getByText('影片暫時無法播放')).toBeTruthy();

    await rerender(<FeedItem {...props} work={work('w1')} player={player} />);

    expect(screen.queryByText('影片暫時無法播放')).toBeNull();
  });

  it('goes back to the cover when the work changes', async () => {
    const { rerender } = await render(<FeedItem {...props} work={work('w1')} player={player} />);
    await act(async () => {
      mockOnFirstFrame?.();
      jest.advanceTimersByTime(250);
    });
    expect(mockVideoMounts).toBe(1);

    await rerender(<FeedItem {...props} work={work('w2')} player={player} />);

    // 重新掛載後 opacity 回到 0，要等新的第一個畫面才會淡入。
    expect(mockVideoMounts).toBe(2);
    expect(opacityOf('video')).toBe(0);
  });

  it('says the video cannot play on an error status, keeping the cover', async () => {
    await render(<FeedItem {...props} work={work('w1')} player={failingPlayer} />);

    expect(screen.getByText('影片暫時無法播放')).toBeTruthy();
    expect(screen.getByTestId('feed-cover')).toBeTruthy();
  });

  it('does not show the error on a work that is not current', async () => {
    await render(<FeedItem {...props} isCurrent={false} work={work('w1')} player={failingPlayer} />);

    expect(screen.queryByText('影片暫時無法播放')).toBeNull();
  });

  it('toggles play on a tap', async () => {
    await render(<FeedItem {...props} work={work('w1')} player={player} />);

    await fireEvent.press(screen.getByRole('button', { name: '播放或暫停' }));

    expect(props.onTogglePlay).toHaveBeenCalledTimes(1);
  });
});
