import { fireEvent, render, screen, waitFor } from '@testing-library/react-native';
import { getThumbnailAsync } from 'expo-video-thumbnails';

import type { PickedVideo } from '../pickVideo';
import { CoverPicker } from './CoverPicker';

jest.mock('expo-video-thumbnails', () => ({ getThumbnailAsync: jest.fn() }));

const video: PickedVideo = { uri: 'file:///v.mp4', durationMs: 10_000, width: 1080, height: 1920, sizeBytes: 1 };

beforeEach(() => {
  jest.mocked(getThumbnailAsync).mockImplementation(async (_uri, options) => ({
    uri: `file:///thumb-${options?.time}.jpg`,
    width: 1080,
    height: 1920,
  }));
});

const layout = (width = 200) => fireEvent(screen.getByTestId('cover-slider'), 'layout', { nativeEvent: { layout: { width, height: 40 } } });
const release = (x: number) => fireEvent(screen.getByTestId('cover-slider'), 'responderRelease', { nativeEvent: { locationX: x } });

describe('CoverPicker', () => {
  it('shows the frame at 1 second by default', async () => {
    await render(<CoverPicker video={video} onChange={jest.fn()} />);
    await waitFor(() => expect(screen.getByTestId('cover-preview').props.source).toEqual({ uri: 'file:///thumb-1000.jpg' }));
    expect(getThumbnailAsync).toHaveBeenCalledWith('file:///v.mp4', { time: 1000 });
  });

  it('uses 0 when the video is shorter than 1 second', async () => {
    await render(<CoverPicker video={{ ...video, durationMs: 800 }} onChange={jest.fn()} />);
    await waitFor(() => expect(getThumbnailAsync).toHaveBeenCalledWith('file:///v.mp4', { time: 0 }));
  });

  it('generates the frame and reports the time when the slider is released', async () => {
    const onChange = jest.fn();
    await render(<CoverPicker video={video} onChange={onChange} />);
    await layout(200);
    await release(100);
    expect(onChange).toHaveBeenCalledWith(5000);
    await waitFor(() => expect(screen.getByTestId('cover-preview').props.source).toEqual({ uri: 'file:///thumb-5000.jpg' }));
    expect(getThumbnailAsync).toHaveBeenLastCalledWith('file:///v.mp4', { time: 5000 });
  });

  it('keeps the time within the video when released outside the track', async () => {
    const onChange = jest.fn();
    await render(<CoverPicker video={video} onChange={onChange} />);
    await layout(200);
    await release(260);
    expect(onChange).toHaveBeenLastCalledWith(10_000);
    await release(-20);
    expect(onChange).toHaveBeenLastCalledWith(0);
  });

  it('moves by one second with the accessibility actions', async () => {
    const onChange = jest.fn();
    await render(<CoverPicker video={video} onChange={onChange} />);
    await fireEvent(screen.getByTestId('cover-slider'), 'accessibilityAction', { nativeEvent: { actionName: 'increment' } });
    expect(onChange).toHaveBeenCalledWith(2000);
  });

  it('ignores the slider while disabled', async () => {
    const onChange = jest.fn();
    await render(<CoverPicker video={video} disabled onChange={onChange} />);
    await layout(200);
    await release(100);
    expect(onChange).not.toHaveBeenCalled();
  });
});
