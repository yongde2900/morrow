import type { Work } from '@/api/gen/models';

// FeedSource 是 FeedPager 的資料來源，由頁面提供；欄位同 useFeed 的回傳。
export type FeedSource = {
  works: Work[];
  fetchNextPage: () => void;
  hasNextPage: boolean;
  isFetchingNextPage: boolean;
  isLoading: boolean;
  isError: boolean;
  refetch: () => void;
};
