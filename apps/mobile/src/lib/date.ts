// 後端的寬限期。回應只有刪除時間，申請時間由它往回推。
const GRACE_PERIOD_MS = 14 * 24 * 60 * 60 * 1000;

const format = (date: Date) => `${date.getFullYear()} 年 ${date.getMonth() + 1} 月 ${date.getDate()} 日`;

// formatDate 用裝置時區顯示日期。
export const formatDate = (iso: string): string => format(new Date(iso));

// requestDateOf 由刪除時間推算申請日期。
export const requestDateOf = (scheduledAt: string): string => format(new Date(Date.parse(scheduledAt) - GRACE_PERIOD_MS));
