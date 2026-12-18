import { useQueryClient } from '@tanstack/react-query';
import { File } from 'expo-file-system';
import { useEffect, useRef, useState } from 'react';

import type { ApiError } from '@/api/fetcher';
import { getListMyWorksQueryKey, useCancelMyWork, useCreateMyWork } from '@/api/gen/endpoints/work/work';

import type { UploadDraft } from '../components/UploadForm';
import { workErrorMessage } from '../errors';
import { startUpload } from '../upload';

const uploadFailedMessage = '上傳沒有完成，請確認網路後再試一次';

type Status = {
  state: 'idle' | 'creating' | 'uploading' | 'failed' | 'done';
  error?: string;
  // canRetry：作品已經建立、上傳斷了，可以用 retry 續傳；建立失敗時是 false，要重新 submit。
  canRetry: boolean;
};

// 一次發布。取消或離開畫面時把它從 ref 拿掉，之後晚到的回應和回呼就不再有作用。
type Job = { workId?: string; upload?: ReturnType<typeof startUpload>; done?: boolean };

// useUploadWork 建立作品並上傳影片。
export const useUploadWork = () => {
  const queryClient = useQueryClient();
  const { mutateAsync: createWork } = useCreateMyWork<ApiError>();
  const { mutateAsync: cancelWork } = useCancelMyWork<ApiError>();
  const [status, setStatus] = useState<Status>({ state: 'idle', canRetry: false });
  const [progress, setProgress] = useState(0);
  const job = useRef<Job>(undefined);

  const refreshMyWorks = () => void queryClient.invalidateQueries({ queryKey: getListMyWorksQueryKey() });

  // 刪除失敗時不處理：server 會把沒傳完的作品改成處理失敗。
  const discard = async (workId: string) => {
    await cancelWork({ workId }).catch(() => {});
    refreshMyWorks();
  };

  const create = async (current: Job, { video, ...input }: UploadDraft) => {
    const response = await createWork({ data: { ...input, sizeBytes: video.sizeBytes } });
    // fetcher 對非 2xx 會丟錯，這裡只是讓型別收窄。
    if (response.status !== 201) {
      throw new Error('unexpected response');
    }
    const { work, uploadUrl } = response.data;
    if (job.current !== current) {
      await discard(work.id);
      return;
    }
    const isCurrent = () => job.current === current;
    current.workId = work.id;
    setStatus({ state: 'uploading', canRetry: false });
    current.upload = startUpload({ uri: video.uri, sizeBytes: video.sizeBytes }, uploadUrl, {
      onProgress: (ratio) => isCurrent() && setProgress(ratio),
      onSuccess: () => {
        if (isCurrent()) {
          current.done = true;
          // 匯出的暫存影片用不到了；失敗或取消時保留給重試。
          try {
            new File(video.uri).delete();
          } catch {
            // 刪不掉不影響已經傳完的作品。
          }
          refreshMyWorks();
          setStatus({ state: 'done', canRetry: false });
        }
      },
      onError: () => isCurrent() && setStatus({ state: 'failed', error: uploadFailedMessage, canRetry: true }),
    });
  };

  const submit = (draft: UploadDraft) => {
    if (job.current) {
      return;
    }
    const current: Job = {};
    job.current = current;
    setProgress(0);
    setStatus({ state: 'creating', canRetry: false });
    create(current, draft).catch(async (error: unknown) => {
      // 作品已經建立但上傳開不起來：先刪掉，重新發布才不會多一支。
      const { workId } = current;
      if (workId && job.current === current) {
        current.workId = undefined;
        await discard(workId);
      }
      if (job.current === current) {
        job.current = undefined;
        setStatus({ state: 'failed', error: workErrorMessage(error), canRetry: false });
      }
    });
  };

  const retry = () => {
    if (status.canRetry && job.current?.upload) {
      setStatus({ state: 'uploading', canRetry: false });
      job.current.upload.resume();
    }
  };

  // cancel 停止上傳並刪除作品。已經傳完的作品不刪。建立中取消時，等建立的回應回來才刪。
  const cancel = async () => {
    const current = job.current;
    if (!current || current.done) {
      return;
    }
    job.current = undefined;
    setProgress(0);
    setStatus({ state: 'idle', canRetry: false });
    await current.upload?.abort().catch(() => {});
    if (current.workId) {
      await discard(current.workId);
    }
  };

  // 畫面消失（例如登出）時停止上傳。
  useEffect(
    () => () => {
      if (!job.current?.done) {
        void job.current?.upload?.abort();
      }
      job.current = undefined;
    },
    [],
  );

  return { ...status, progress, submit, retry, cancel };
};
