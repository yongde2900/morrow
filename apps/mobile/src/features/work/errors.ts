import { ApiError } from '@/api/fetcher';

export const tagsMessage = '請選 1 到 5 個風格標籤';

const messages: Record<string, string> = {
  INVALID_DESCRIPTION: '作品描述最多 300 字、10 行',
  INVALID_TAGS: tagsMessage,
  INVALID_COVER_TIME: '封面時間不正確，請重新選擇',
  VIDEO_TOO_LARGE: '影片檔案太大，請選 1 GB 以內的影片',
  SERVICE_NOT_FOUND: '找不到這個服務，請重新選擇',
  NOT_DESIGNER: '只有設計師可以上傳作品',
};

// workErrorMessage 依後端的 code 回傳中文訊息，不使用後端的 title。不是 ApiError 的都當成連線問題。
export const workErrorMessage = (error: unknown): string => {
  if (!(error instanceof ApiError)) {
    return '連線中斷，請再試一次';
  }
  if (error.code === 'INVALID_TAG') {
    const tag = error.problem?.detail;
    return typeof tag === 'string' ? `標籤「${tag}」不能用，標籤要 1 到 20 個字，不能有空白或 #` : '標籤格式不正確';
  }
  return messages[error.code] ?? '發生錯誤，請稍後再試';
};
