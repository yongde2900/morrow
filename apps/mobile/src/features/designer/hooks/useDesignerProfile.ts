import { ApiError } from '@/api/fetcher';
import { useGetDesigner } from '@/api/gen/endpoints/designer/designer';

const isNotFound = (error: unknown) => error instanceof ApiError && error.status === 404;

// useDesignerProfile 取得設計師頁。notFound：不是設計師或已隱藏，重試也不會變，所以不重試。
export const useDesignerProfile = (userId: string) => {
  const { data, error, isLoading } = useGetDesigner(userId, {
    query: { retry: (count, failure) => !isNotFound(failure) && count < 3 },
  });
  return {
    profile: data?.status === 200 ? data.data : undefined,
    notFound: isNotFound(error),
    isLoading,
  };
};
