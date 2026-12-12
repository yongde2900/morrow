import type { ApiError } from '@/api/fetcher';
import { useUpdateMyDesignerContact } from '@/api/gen/endpoints/designer/designer';

import { useInvalidateMyDesignerPage } from './useDesignerProfile';

// useUpdateContact 儲存成功後讓自己的設計師頁失效，回到 M3 時看到新的聯繫方式。
export const useUpdateContact = () =>
  useUpdateMyDesignerContact<ApiError>({ mutation: { onSuccess: useInvalidateMyDesignerPage() } });
