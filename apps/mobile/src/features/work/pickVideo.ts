import * as ImagePicker from 'expo-image-picker';

export type PickedVideo = { uri: string; durationMs: number; width: number; height: number; sizeBytes: number };

const maxDurationMs = 120_000;

// pickVideo 從相簿選一支影片。iOS 會先匯出成 H.264 1080p，所以上傳的是匯出後的檔案。
// 超過 120 秒或不是直式回 'invalid'；寬高是 0（系統沒給）時也算不是直式。
export type PickResult = PickedVideo | 'cancelled' | 'invalid' | 'unreadable' | 'too-large';

const maxSizeBytes = 1024 ** 3;

// 'unreadable'：系統沒給檔案大小；'too-large'：超過 1 GiB。picker 本身失敗（匯出、iCloud 下載）會 reject，由呼叫端處理。
export const pickVideo = async (): Promise<PickResult> => {
  const result = await ImagePicker.launchImageLibraryAsync({
    mediaTypes: ['videos'],
    // videoExportPreset 在 SDK 58 標為 deprecated，但仍是把 iOS 影片匯出成 H.264 1080p 的唯一選項，
    // 上傳的檔案才不會是原始的高碼率影片。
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
  if (!fileSize) {
    return 'unreadable';
  }
  if (fileSize > maxSizeBytes) {
    return 'too-large';
  }
  return { uri, durationMs, width, height, sizeBytes: fileSize };
};
