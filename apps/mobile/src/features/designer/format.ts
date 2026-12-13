import type { DesignerService } from '@/api/gen/models';

// 不用 toLocaleString：千分位固定用逗號，不跟著裝置地區變。
export const formatPrice = (price: number, isStarting: boolean): string =>
  `NT$ ${String(price).replace(/\B(?=(\d{3})+$)/g, ',')}${isStarting ? ' 起' : ''}`;

export const formatServiceMeta = ({ durationMinutes, price, priceIsStarting }: DesignerService): string => {
  const priceText = formatPrice(price, priceIsStarting);
  return durationMinutes === undefined ? priceText : `約 ${durationMinutes} 分鐘 · ${priceText}`;
};

// @ 開頭是 LINE 官方帳號，和個人 ID 的網址不同。
export const lineUrl = (id: string): string =>
  id.startsWith('@') ? `https://line.me/R/ti/p/${id}` : `https://line.me/ti/p/~${id}`;
