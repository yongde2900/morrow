// formatDate 用裝置時區顯示日期。
export const formatDate = (iso: string): string => {
  const date = new Date(iso);
  return `${date.getFullYear()} 年 ${date.getMonth() + 1} 月 ${date.getDate()} 日`;
};
