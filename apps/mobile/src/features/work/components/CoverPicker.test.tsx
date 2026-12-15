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

const slider = () => screen.getByTestId('cover-slider');
const release = (ms: number) => fireEvent(slider(), 'slidingComplete', ms);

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
    await release(5000);
    expect(onChange).toHaveBeenCalledWith(5000);
    await waitFor(() => expect(screen.getByTestId('cover-preview').props.source).toEqual({ uri: 'file:///thumb-5000.jpg' }));
    expect(getThumbnailAsync).toHaveBeenLastCalledWith('file:///v.mp4', { time: 5000 });
  });

  it('only moves the label while dragging', async () => {
    const onChange = jest.fn();
    await render(<CoverPicker video={video} onChange={onChange} />);
    await fireEvent(slider(), 'valueChange', 7000);
    expect(screen.getByText('封面 0:07 / 0:10')).toBeTruthy();
    expect(onChange).not.toHaveBeenCalled();
  });

  it('disables the slider', async () => {
    await render(<CoverPicker video={video} disabled onChange={jest.fn()} />);
    expect(slider().props.disabled).toBe(true);
  });
});
