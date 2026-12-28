import { act, fireEvent, render, screen } from '@testing-library/react-native';

import { createRef } from 'react';

import type { PickedVideo } from '../pickVideo';
import { CoverPicker, type CoverPickerHandle } from './CoverPicker';

// 假的 player：play/pause 像真的一樣發出 playingChange。
const mockCreatePlayer = () => {
  const listeners: Record<string, Set<(payload: object) => void>> = {};
  const player = {
    currentTime: 0,
    duration: 10,
    muted: false,
    loop: true,
    playing: false,
    timeUpdateEventInterval: 0,
    addListener: (name: string, listener: (payload: object) => void) => {
      (listeners[name] ??= new Set()).add(listener);
      return { remove: () => listeners[name].delete(listener) };
    },
    emit: (name: string, payload: object) => listeners[name]?.forEach((listener) => listener(payload)),
    play: jest.fn(() => {
      player.playing = true;
      player.emit('playingChange', { isPlaying: true });
    }),
    pause: jest.fn(() => {
      player.playing = false;
      player.emit('playingChange', { isPlaying: false });
    }),
  };
  return player;
};
let mockPlayer: ReturnType<typeof mockCreatePlayer>;
let mockSource: unknown;

jest.mock('expo-video', () => {
  const { useState } = require('react');
  const { View } = require('react-native');
  return {
    useVideoPlayer: (source: unknown, setup: (player: object) => void) =>
      useState(() => {
        mockSource = source;
        mockPlayer = mockCreatePlayer();
        setup(mockPlayer);
        return mockPlayer;
      })[0],
    VideoView: (props: object) => <View testID="video" {...props} />,
  };
});

const video: PickedVideo = { uri: 'file:///v.mp4', durationMs: 10_000, width: 1080, height: 1920, sizeBytes: 1 };

const renderPicker = async (props: Partial<Parameters<typeof CoverPicker>[0]> = {}) => {
  const onChange = jest.fn();
  const view = await render(<CoverPicker video={video} onChange={onChange} {...props} />);
  await fireEvent(bar(), 'layout', { nativeEvent: { layout: { width: 200 } } });
  return { onChange, view };
};

const bar = () => screen.getByLabelText('封面時間');
const touch = (x: number, type: 'responderGrant' | 'responderMove' = 'responderGrant') =>
  fireEvent(bar(), type, { nativeEvent: { locationX: x } });
const press = (name: string) => fireEvent.press(screen.getByRole('button', { name }));
const playTo = (seconds: number) =>
  act(() => {
    mockPlayer.currentTime = seconds;
    mockPlayer.emit('timeUpdate', { currentTime: seconds });
  });

describe('CoverPicker', () => {
  it('starts muted and paused on the 1 second frame, showing the cover, current time and length', async () => {
    await renderPicker();

    expect(mockSource).toBe('file:///v.mp4');
    expect(mockPlayer).toMatchObject({ currentTime: 1, muted: true, loop: false });
    expect(mockPlayer.timeUpdateEventInterval).toBeGreaterThan(0);
    expect(mockPlayer.play).not.toHaveBeenCalled();
    expect(screen.getByText('封面 0:01')).toBeTruthy();
    expect(screen.getByText('0:01')).toBeTruthy();
    expect(screen.getByText('0:10')).toBeTruthy();
  });

  it('starts at 0 when the video is shorter than 1 second', async () => {
    await renderPicker({ video: { ...video, durationMs: 800 } });
    expect(mockPlayer.currentTime).toBe(0);
    expect(screen.getByText('封面 0:00')).toBeTruthy();
  });

  it('seeks to where the bar is touched and dragged, and reports the time', async () => {
    const { onChange } = await renderPicker();

    await touch(100);
    expect(mockPlayer.currentTime).toBe(5);
    expect(onChange).toHaveBeenLastCalledWith(5000);
    expect(screen.getByText('封面 0:05')).toBeTruthy();
    expect(screen.getByText('0:05')).toBeTruthy();

    await touch(140, 'responderMove');
    expect(mockPlayer.currentTime).toBe(7);
    expect(onChange).toHaveBeenLastCalledWith(7000);
  });

  it('keeps the time within the video when dragged outside the bar', async () => {
    const { onChange } = await renderPicker();

    await touch(-50, 'responderMove');
    expect(mockPlayer.currentTime).toBe(0);
    expect(onChange).toHaveBeenLastCalledWith(0);

    // 上限比影片長度小 1ms：等於長度的話 server 會改截倒數 1 秒。
    await touch(500, 'responderMove');
    expect(mockPlayer.currentTime).toBe(9.999);
    expect(onChange).toHaveBeenLastCalledWith(9999);
    expect(screen.getByText('封面 0:09')).toBeTruthy();
  });

  it('plays, follows the playback time, and takes the frame it is paused on', async () => {
    const { onChange } = await renderPicker();

    await press('播放');
    expect(mockPlayer.play).toHaveBeenCalled();
    await playTo(3);
    expect(screen.getByText('封面 0:03')).toBeTruthy();
    // 播放中只更新自己的畫面，不讓整張表單每 100ms 重畫。
    expect(onChange).not.toHaveBeenCalled();

    mockPlayer.currentTime = 4.2504;
    await press('暫停');
    expect(mockPlayer.pause).toHaveBeenCalled();
    expect(onChange).toHaveBeenLastCalledWith(4250);
    expect(screen.getByText('封面 0:04')).toBeTruthy();
    expect(screen.getByRole('button', { name: '播放' })).toBeTruthy();
  });

  it('takes the last frame when playback ends by itself, and replays from the start', async () => {
    const { onChange } = await renderPicker();
    await press('播放');

    await act(() => {
      mockPlayer.currentTime = 10;
      mockPlayer.playing = false;
      mockPlayer.emit('playingChange', { isPlaying: false });
    });
    expect(onChange).toHaveBeenLastCalledWith(9999);

    await press('播放');
    expect(mockPlayer.currentTime).toBe(0);
    expect(mockPlayer.play).toHaveBeenCalledTimes(2);
  });

  it('stops playback when the bar is dragged, and ignores late time updates', async () => {
    const { onChange } = await renderPicker();
    await press('播放');

    await touch(100);
    expect(mockPlayer.pause).toHaveBeenCalled();
    await act(() => mockPlayer.emit('timeUpdate', { currentTime: 2 }));

    expect(onChange).toHaveBeenLastCalledWith(5000);
    expect(screen.getByText('封面 0:05')).toBeTruthy();
    expect(screen.getByRole('button', { name: '播放' })).toBeTruthy();
  });

  it('ignores the bar and the play button when disabled', async () => {
    const { onChange } = await renderPicker({ disabled: true });

    await touch(100);
    await fireEvent(bar(), 'accessibilityAction', { nativeEvent: { actionName: 'increment' } });
    await press('播放');

    expect(mockPlayer.currentTime).toBe(1);
    expect(mockPlayer.play).not.toHaveBeenCalled();
    expect(onChange).not.toHaveBeenCalled();
    expect(bar().props.accessibilityState).toMatchObject({ disabled: true });
    expect(screen.getByRole('button', { name: '播放' }).props.accessibilityState).toMatchObject({ disabled: true });
  });

  it('pauses when it becomes disabled during playback', async () => {
    const { view, onChange } = await renderPicker();
    await press('播放');
    await playTo(3);

    expect(onChange).not.toHaveBeenCalled();

    await view.rerender(<CoverPicker video={video} disabled onChange={onChange} />);

    expect(mockPlayer.pause).toHaveBeenCalled();
    expect(onChange).toHaveBeenCalledTimes(1);
    expect(onChange).toHaveBeenLastCalledWith(3000);
  });

  it('does not report again when disabled while paused', async () => {
    const { view, onChange } = await renderPicker();

    await view.rerender(<CoverPicker video={video} disabled onChange={onChange} />);

    expect(onChange).not.toHaveBeenCalled();
  });

  it('lets the form stop playback and take the current position right away', async () => {
    const ref = createRef<CoverPickerHandle>();
    const { onChange } = await renderPicker({ ref });
    let taken: number | undefined;

    await act(() => {
      taken = ref.current?.stopPlayback();
    });
    expect(taken).toBeUndefined();

    await press('播放');
    mockPlayer.currentTime = 3;
    await act(() => {
      taken = ref.current?.stopPlayback();
    });
    expect(taken).toBe(3000);
    expect(mockPlayer.pause).toHaveBeenCalled();
    expect(onChange).toHaveBeenLastCalledWith(3000);
  });

  // E：影片實際長度和選影片時拿到的長度可能不同。
  it.each([
    ['shorter', 9.8, 9.8, 0],
    ['longer', 10.4, 10, 10],
    ['unknown', 0, 10, 0],
  ])('replays only at the real end when the player length is %s', async (_name, duration, at, expected) => {
    await renderPicker();
    mockPlayer.duration = duration;
    mockPlayer.currentTime = at;

    await press('播放');

    expect(mockPlayer.currentTime).toBe(expected);
  });

  // B：暫停時 iOS 的「原況文字」按鈕會蓋住預覽。
  it('turns off video frame analysis', async () => {
    await renderPicker();
    expect(screen.getByTestId('video').props.allowsVideoFrameAnalysis).toBe(false);
  });

  it('is adjustable by 1 second steps with VoiceOver', async () => {
    const { onChange } = await renderPicker();

    expect(bar().props.accessibilityRole).toBe('adjustable');
    expect(bar().props.accessibilityValue).toEqual({ min: 0, max: 10, now: 1, text: '0:01' });

    await fireEvent(bar(), 'accessibilityAction', { nativeEvent: { actionName: 'increment' } });
    expect(mockPlayer.currentTime).toBe(2);
    expect(onChange).toHaveBeenLastCalledWith(2000);

    await fireEvent(bar(), 'accessibilityAction', { nativeEvent: { actionName: 'decrement' } });
    expect(mockPlayer.currentTime).toBe(1);
    expect(onChange).toHaveBeenLastCalledWith(1000);
  });

  it('starts at initialMs when given', async () => {
    await renderPicker({ initialMs: 4_200 });
    expect(mockPlayer.currentTime).toBe(4.2);
    expect(screen.getByText('0:04')).toBeOnTheScreen();
  });
});
