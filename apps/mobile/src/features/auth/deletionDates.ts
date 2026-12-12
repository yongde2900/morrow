import { formatDate } from '@/lib/date';

// 後端的寬限期。回應只有刪除時間，申請時間由它往回推。
const GRACE_PERIOD_MS = 14 * 24 * 60 * 60 * 1000;

// requestDateOf 由刪除時間推算申請日期。
export const requestDateOf = (scheduledAt: string): string =>
  formatDate(new Date(Date.parse(scheduledAt) - GRACE_PERIOD_MS).toISOString());
