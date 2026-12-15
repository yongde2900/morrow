import type { WorkFailureReason } from '@/api/gen/models';
import { formatPrice } from '@/lib/price';

export const formatWorkPrice = (price: number, isStarting: boolean): string => formatPrice(price, isStarting);

export const failureReasonText = (reason: WorkFailureReason): string => {
  switch (reason) {
    case 'transcode_failed':
      return '影片處理失敗';
    case 'upload_expired':
      return '上傳超過時間沒有完成';
    case 'not_vertical':
      return '影片不是直式的';
    case 'too_long':
      return '影片超過 120 秒';
  }
};
