import { ApiError } from '@/api/fetcher';
import { useGetWork } from '@/api/gen/endpoints/work/work';

const isNotFound = (error: unknown) => error instanceof ApiError && error.status === 404;

// useWork 取得作品。notFound：作品不存在、未發布或已下架，重試也不會變，所以不重試。
export const useWork = (id: string) => {
  const { data, error, isLoading } = useGetWork(id, {
    query: { retry: (count, failure) => !isNotFound(failure) && count < 3 },
  });
  return {
    work: data?.status === 200 ? data.data : undefined,
    notFound: isNotFound(error),
    isLoading,
  };
};
