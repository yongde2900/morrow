import { keepPreviousData } from '@tanstack/react-query';

import { useListStyleTags } from '@/api/gen/endpoints/work/work';

// useStyleTags 取得風格標籤建議。q 空白時是最常用的標籤；輸入時保留上一次的結果，清單不會閃爍。
export const useStyleTags = (q: string) =>
  useListStyleTags({ category: 'hair', q: q || undefined }, { query: { placeholderData: keepPreviousData } });
