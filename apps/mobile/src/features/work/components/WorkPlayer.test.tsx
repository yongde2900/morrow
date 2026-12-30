import { fireEvent, render, screen } from '@testing-library/react-native';
import { act } from 'react';
import { AppState, Text } from 'react-native';

import type { Work } from '@/api/gen/models';

import { WorkPlayer } from './WorkPlayer';

jest.mock('react-native-safe-area-context', () => require('react-native-safe-area-context/jest/mock').default);

const mockPlayer = { loop: false, play: jest.fn(), pause: jest.fn() };
let mockSetup: ((player: typeof mockPlayer) => void) | undefined;
let mockSource: unknown;
let mockSetupDone = false;

jest.mock('expo-video', () => {
  const { View } = require('react-native');
  return {
    useVideoPlayer: (source: unknown, setup: (player: typeof mockPlayer) => void) => {
      mockSource = source;
      mockSetup = setup;
      // 真的 hook 只在建立 player 時跑一次 setup。
      if (!mockSetupDone) {
        mockSetupDone = true;
        setup(mockPlayer);
      }
      return mockPlayer;
    },
    VideoView: (props: object) => <View testID="video" {...props} />,
  };
});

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

const element = (active: boolean, overrides: Partial<Work> = {}, onOpenDesigner = jest.fn()) => (
  <WorkPlayer work={{ ...work, ...overrides }} active={active} header={<Text>返回</Text>} onOpenDesigner={onOpenDesigner} />
);

const renderPlayer = async (overrides: Partial<Work> = {}, active = true) => {
  const onOpenDesigner = jest.fn();
  const view = await render(element(active, overrides, onOpenDesigner));
  return { onOpenDesigner, ...view };
};

let appStateListener: (state: string) => void;
const originalState = Object.getOwnPropertyDescriptor(AppState, 'currentState');

afterEach(() => {
  jest.restoreAllMocks();
  if (originalState) Object.defineProperty(AppState, 'currentState', originalState);
  else delete (AppState as { currentState?: unknown }).currentState;
});

beforeEach(() => {
  jest.spyOn(AppState, 'addEventListener').mockImplementation((_type, listener) => {
    appStateListener = listener as (state: string) => void;
    return { remove: jest.fn() };
  });
  Object.defineProperty(AppState, 'currentState', { value: 'active', configurable: true });
  mockSetupDone = false;
  mockPlayer.play.mockClear();
  mockPlayer.pause.mockClear();
  mockPlayer.loop = false;
});

describe('WorkPlayer', () => {
  it('shows the header, the description, the tags and the service with its price once expanded', async () => {
    await renderPlayer();
    await fireEvent.press(screen.getByLabelText('展開作品資訊'));

    for (const text of ['返回', '韓系染髮', '#韓系', '#霧面棕', '小安 的這項服務', '染髮 · NT$ 3,200 起']) {
      expect(screen.getByText(text)).toBeTruthy();
    }
  });

  it('hides the service without one, and the description when empty', async () => {
    await renderPlayer({ service: undefined, description: '' });
    await fireEvent.press(screen.getByLabelText('展開作品資訊'));

    expect(screen.queryByText(/NT\$/)).toBeNull();
    expect(screen.queryByText('韓系染髮')).toBeNull();
    expect(screen.queryByText('聯繫設計師')).toBeNull();
  });

  it('opens the designer from the contact button', async () => {
    const { onOpenDesigner } = await renderPlayer();
    await fireEvent.press(screen.getByLabelText('展開作品資訊'));

    await fireEvent.press(screen.getByRole('button', { name: '聯繫設計師' }));

    expect(onOpenDesigner).toHaveBeenCalledTimes(1);
  });

  it('opens the designer from the name', async () => {
    const { onOpenDesigner } = await renderPlayer();

    await fireEvent.press(screen.getByRole('button', { name: '小安' }));

    expect(onOpenDesigner).toHaveBeenCalledTimes(1);
  });

  it('tells the designer an unlisted work is not visible to customers', async () => {
    await renderPlayer({ unlisted: true });

    expect(screen.getByText('已下架，顧客看不到這支作品')).toBeTruthy();
  });

  it('does not show a hidden reason for an unlisted work', async () => {
    await renderPlayer({ unlisted: true, hiddenReason: '違反社群規範' });

    expect(screen.queryByText('違反社群規範')).toBeNull();
  });

  it('tells the designer a hidden work is not visible to customers', async () => {
    await renderPlayer({ status: 'hidden', hiddenReason: '違反社群規範' });

    expect(screen.getByText('被管理員下架，顧客看不到這支作品')).toBeTruthy();
    expect(screen.getByText('違反社群規範')).toBeTruthy();
  });

  it('tells the designer a draft is not visible to customers', async () => {
    await renderPlayer({ status: 'draft' });

    expect(screen.getByText('草稿，顧客看不到這支作品')).toBeTruthy();
  });

  it('shows no notice for a published work', async () => {
    await renderPlayer();

    expect(screen.queryByText('已下架，顧客看不到這支作品')).toBeNull();
    expect(screen.queryByText('被管理員下架，顧客看不到這支作品')).toBeNull();
  });

  it('plays the published stream, looping, and autoplays', async () => {
    await renderPlayer();

    expect(mockSource).toBe(work.playbackUrl);
    const player = { ...mockPlayer, play: jest.fn(), loop: false };
    mockSetup?.(player);
    expect(player.loop).toBe(true);
    expect(player.play).toHaveBeenCalledTimes(1);
  });

  it('pauses on a tap while playing and plays again on the next tap', async () => {
    await renderPlayer();
    mockPlayer.play.mockClear(); // 排除自動播放那一次
    const video = screen.getByLabelText('播放或暫停');

    await fireEvent.press(video);
    expect(mockPlayer.pause).toHaveBeenCalledTimes(1);

    await fireEvent.press(video);
    expect(mockPlayer.play).toHaveBeenCalledTimes(1);
  });

  it('pauses when its page is covered and plays again when it is back', async () => {
    const { rerender } = await renderPlayer();
    mockPlayer.play.mockClear();

    await rerender(element(false));
    expect(mockPlayer.pause).toHaveBeenCalled();
    expect(mockPlayer.play).not.toHaveBeenCalled();

    await rerender(element(true));
    expect(mockPlayer.play).toHaveBeenCalledTimes(1);
  });

  it('stays paused after a blur and focus when the user paused with a tap', async () => {
    const { rerender } = await renderPlayer();
    await fireEvent.press(screen.getByLabelText('播放或暫停'));
    mockPlayer.play.mockClear();

    await rerender(element(false));
    await rerender(element(true));

    expect(mockPlayer.play).not.toHaveBeenCalled();
  });

  it('pauses while the app is not active and plays when it returns', async () => {
    await renderPlayer();
    mockPlayer.play.mockClear();

    await act(async () => appStateListener('background'));
    expect(mockPlayer.pause).toHaveBeenCalled();

    await act(async () => appStateListener('active'));
    expect(mockPlayer.play).toHaveBeenCalledTimes(1);
  });
});
