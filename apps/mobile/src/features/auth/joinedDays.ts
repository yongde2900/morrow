const dayMs = 24 * 60 * 60 * 1000;

// joinedDays 是「加入 Morrow 第 N 天」的 N：手機時區的日曆日期相減再加 1，註冊當天是第 1 天。
export const joinedDays = (createdAt: string, now: Date): number => {
  const start = new Date(createdAt);
  // 用 UTC 的日期值相減，避開日光節約時間讓一天不是 24 小時。
  const day = (d: Date) => Date.UTC(d.getFullYear(), d.getMonth(), d.getDate());
  return Math.round((day(now) - day(start)) / dayMs) + 1;
};
