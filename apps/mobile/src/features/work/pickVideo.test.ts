import * as ImagePicker from 'expo-image-picker';

import { pickVideo } from './pickVideo';

jest.mock('expo-image-picker', () => ({
  launchImageLibraryAsync: jest.fn(),
  VideoExportPreset: { H264_1920x1080: 7 },
}));

const pick = (asset?: Record<string, unknown>) =>
  jest.mocked(ImagePicker.launchImageLibraryAsync).mockResolvedValue(
    (asset ? { canceled: false, assets: [asset] } : { canceled: true, assets: null }) as ImagePicker.ImagePickerResult,
  );

const asset = { uri: 'file:///v.mp4', duration: 30_000, width: 1080, height: 1920, fileSize: 5_000_000 };

describe('pickVideo', () => {
  it('opens the library for videos exported as H.264 1080p', async () => {
    pick(asset);
    await pickVideo();
    expect(ImagePicker.launchImageLibraryAsync).toHaveBeenCalledWith({ mediaTypes: ['videos'], videoExportPreset: 7 });
  });

  it('returns cancelled when the picker is dismissed', async () => {
    pick();
    expect(await pickVideo()).toBe('cancelled');
  });

  it('rejects a video longer than 120 seconds', async () => {
    pick({ ...asset, duration: 121_000 });
    expect(await pickVideo()).toBe('invalid');
  });

  it('rejects a landscape or square video', async () => {
    pick({ ...asset, width: 1920, height: 1080 });
    expect(await pickVideo()).toBe('invalid');
    pick({ ...asset, width: 1080, height: 1080 });
    expect(await pickVideo()).toBe('invalid');
  });

  it('reports a video whose size is unknown', async () => {
    pick({ ...asset, fileSize: undefined });
    expect(await pickVideo()).toBe('unreadable');
    pick({ ...asset, fileSize: 0 });
    expect(await pickVideo()).toBe('unreadable');
  });

  it('rejects a video over 1 GiB but accepts exactly 1 GiB', async () => {
    pick({ ...asset, fileSize: 1024 ** 3 + 1 });
    expect(await pickVideo()).toBe('too-large');
    pick({ ...asset, fileSize: 1024 ** 3 });
    expect(await pickVideo()).toMatchObject({ sizeBytes: 1024 ** 3 });
  });

  it('returns the fields of a valid video, including exactly 120 seconds', async () => {
    pick({ ...asset, duration: 120_000 });
    expect(await pickVideo()).toEqual({ uri: 'file:///v.mp4', durationMs: 120_000, width: 1080, height: 1920, sizeBytes: 5_000_000 });
  });
});
