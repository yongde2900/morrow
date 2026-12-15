import * as ImagePicker from 'expo-image-picker';

export type PickedVideo = { uri: string; durationMs: number; width: number; height: number; sizeBytes: number };

const maxDurationMs = 120_000;

// pickVideo 從相簿選一支影片。iOS 會先匯出成 H.264 1080p，所以上傳的是匯出後的檔案。
// 超過 120 秒或不是直式回 'invalid'；寬高是 0（系統沒給）時也算不是直式。
export const pickVideo = async (): Promise<PickedVideo | 'cancelled' | 'invalid'> => {
  const result = await ImagePicker.launchImageLibraryAsync({
    mediaTypes: ['videos'],
    videoExportPreset: ImagePicker.VideoExportPreset.H264_1920x1080,
  });
  if (result.canceled) {
    return 'cancelled';
  }
  const { uri, duration, width, height, fileSize } = result.assets[0];
  const durationMs = duration ?? 0;
  if (durationMs > maxDurationMs || width >= height) {
    return 'invalid';
  }
  return { uri, durationMs, width, height, sizeBytes: fileSize ?? 0 };
};
