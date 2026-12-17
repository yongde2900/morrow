import { keepPreviousData } from '@tanstack/react-query';
import { useEffect, useState } from 'react';

import { useListStyleTags } from '@/api/gen/endpoints/work/work';

const debounceMs = 300;

// useStyleTags 取得風格標籤建議。q 空白時是最常用的標籤；輸入時等停下 300ms 才查，並保留上一次的結果，清單不會閃爍。
export const useStyleTags = (q: string) => {
  const [debounced, setDebounced] = useState(q);
  useEffect(() => {
    const timer = setTimeout(() => setDebounced(q), debounceMs);
    return () => clearTimeout(timer);
  }, [q]);
  return useListStyleTags({ category: 'hair', q: debounced || undefined }, { query: { placeholderData: keepPreviousData } });
};
