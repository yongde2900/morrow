import { useQueryClient } from '@tanstack/react-query';

import { ApiError } from '@/api/fetcher';
import {
  getGetWorkQueryKey,
  getListDesignerWorksQueryKey,
  getListMyWorksQueryKey,
  useUpdateMyWorkContent,
} from '@/api/gen/endpoints/work/work';
import type { Work } from '@/api/gen/models';

import { defaultCoverTimeMs } from '../components/CoverPicker';
import type { EditInitial, WorkFields } from '../components/UploadForm';
import { workErrorMessage } from '../errors';
import { workActionError } from './useManageWorks';
import { useWork } from './useWork';

// editInitial 把作品轉成編輯表單的初始值；不能編輯（處理中或失敗、沒有可播的影片）時回傳 undefined。草稿還沒轉檔完成時沒有影片時長，也不能編輯。
export const editInitial = (work: Work): EditInitial | undefined => {
  if ((work.status !== 'published' && work.status !== 'hidden' && work.status !== 'draft') || !work.playbackUrl || work.durationMs === undefined) {
    return undefined;
  }
  return {
    video: { uri: work.playbackUrl, durationMs: work.durationMs },
    coverTimeMs: work.coverTimeMs ?? defaultCoverTimeMs(work.durationMs),
    description: work.description,
    tags: work.tags.map((tag) => tag.name),
    serviceId: work.service?.id,
  };
};

const editErrorMessage = (error: unknown) =>
  error instanceof ApiError && (error.code === 'WORK_STATUS_CONFLICT' || error.code === 'WORK_NOT_FOUND')
    ? workActionError(error)
    : workErrorMessage(error);

// useEditWork 取得要編輯的作品並儲存；成功後讓這支作品、自己的清單和設計師頁的作品失效。
export const useEditWork = (id: string, designerId: string) => {
  const queryClient = useQueryClient();
  const { work, isLoading } = useWork(id);
  const mutation = useUpdateMyWorkContent<ApiError>({
    mutation: {
      onSuccess: async () => {
        await Promise.all([
          queryClient.invalidateQueries({ queryKey: getGetWorkQueryKey(id) }),
          queryClient.invalidateQueries({ queryKey: getListMyWorksQueryKey() }),
          queryClient.invalidateQueries({ queryKey: getListDesignerWorksQueryKey(designerId) }),
        ]);
      },
    },
  });
  return {
    initial: work ? editInitial(work) : undefined,
    isLoading,
    saving: mutation.isPending,
    error: mutation.error ? editErrorMessage(mutation.error) : undefined,
    save: (fields: WorkFields) => mutation.mutateAsync({ workId: id, data: fields }),
  };
};
