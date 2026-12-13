import type { ApiError } from '@/api/fetcher';
import {
  useCreateMyDesignerService,
  useDeleteMyDesignerService,
  useReorderMyDesignerServices,
  useUpdateMyDesignerService,
} from '@/api/gen/endpoints/designer/designer';

import { useInvalidateMyDesignerPage } from './useDesignerProfile';

// 服務項目的寫入；成功後讓自己的設計師頁失效，M3 和 M10 的清單都來自它。
const useMutationOptions = () => ({ mutation: { onSuccess: useInvalidateMyDesignerPage() } });

export const useCreateService = () => useCreateMyDesignerService<ApiError>(useMutationOptions());
export const useUpdateService = () => useUpdateMyDesignerService<ApiError>(useMutationOptions());
export const useDeleteService = () => useDeleteMyDesignerService<ApiError>(useMutationOptions());
export const useReorderServices = () => useReorderMyDesignerServices<ApiError>(useMutationOptions());
