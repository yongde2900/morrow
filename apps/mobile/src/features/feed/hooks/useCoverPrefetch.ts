import { Image } from 'expo-image';
import { useEffect, useRef } from 'react';

import type { Work } from '@/api/gen/models';

export const coverPrefetchAhead = 5;
export const coverCachePolicy = 'memory-disk';

// 快速連滑時封面來不及在掛載後才下載，所以先把畫面上這支後面 5 支的封面載進快取。
// 每個網址只要求一次；下載失敗就算了，格子掛載時 expo-image 會自己再載。
export function useCoverPrefetch(works: Work[], onScreen: number) {
  const requested = useRef(new Set<string>());

  useEffect(() => {
    const urls: string[] = [];
    for (const work of works.slice(onScreen + 1, onScreen + 1 + coverPrefetchAhead)) {
      if (work.coverUrl && !requested.current.has(work.coverUrl)) {
        requested.current.add(work.coverUrl);
        urls.push(work.coverUrl);
      }
    }
    if (urls.length > 0) Image.prefetch(urls, coverCachePolicy).catch(() => {});
  }, [works, onScreen]);
}
