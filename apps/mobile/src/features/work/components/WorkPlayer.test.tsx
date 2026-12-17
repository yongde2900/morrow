import { fireEvent, render, screen } from '@testing-library/react-native';
import { Text } from 'react-native';

import type { Work } from '@/api/gen/models';

import { WorkPlayer } from './WorkPlayer';

jest.mock('react-native-safe-area-context', () => require('react-native-safe-area-context/jest/mock').default);

const mockPlayer = { loop: false, playing: true, play: jest.fn(), pause: jest.fn() };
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

const renderPlayer = async (overrides: Partial<Work> = {}) => {
  const onOpenDesigner = jest.fn();
  await render(<WorkPlayer work={{ ...work, ...overrides }} header={<Text>返回</Text>} onOpenDesigner={onOpenDesigner} />);
  return { onOpenDesigner };
};

beforeEach(() => {
  mockSetupDone = false;
  mockPlayer.play.mockClear();
  mockPlayer.pause.mockClear();
  mockPlayer.loop = false;
  mockPlayer.playing = true;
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

    mockPlayer.playing = false;
    await fireEvent.press(video);
    expect(mockPlayer.play).toHaveBeenCalledTimes(1);
  });
});
