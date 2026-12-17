import type { DesignerService } from '@/api/gen/models';
import { formatPrice } from '@/lib/price';

export const formatServiceMeta = ({ durationMinutes, price, priceIsStarting }: DesignerService): string => {
  const priceText = formatPrice(price, priceIsStarting);
  return durationMinutes === undefined ? priceText : `約 ${durationMinutes} 分鐘 · ${priceText}`;
};

// @ 開頭是 LINE 官方帳號，和個人 ID 的網址不同。
export const lineUrl = (id: string): string =>
  id.startsWith('@') ? `https://line.me/R/ti/p/${id}` : `https://line.me/ti/p/~${id}`;
