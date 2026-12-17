import { Upload } from 'tus-js-client';

type Handlers = { onProgress: (ratio: number) => void; onSuccess: () => void; onError: (e: Error) => void };

const retryDelays = [0, 1000, 3000, 5000, 10000];

// startUpload 用 tus 把影片傳到 server 給的 uploadUrl。斷線時依 retryDelays 自動重試，
// 重試用完呼叫 onError，之後 resume 從 server 收到的位置續傳。
export const startUpload = (file: { uri: string; sizeBytes: number }, uploadUrl: string, handlers: Handlers) => {
  let aborted = false;

  const start = () => {
    // React Native 版的 tus 接受 { uri }，型別定義沒有列出。
    const upload: Upload = new Upload({ uri: file.uri } as unknown as Blob, {
      uploadUrl,
      uploadSize: file.sizeBytes,
      retryDelays,
      // tus 還在開檔案時 abort 不會生效（開始送出時會清掉中止旗標），所以每個請求送出前再檢查一次。
      onBeforeRequest: () => {
        if (aborted) {
          void upload.abort();
          throw new Error('upload aborted');
        }
      },
      onProgress: (sent, total) => handlers.onProgress(sent / total),
      onSuccess: () => handlers.onSuccess(),
      onError: (error) => handlers.onError(error),
    });
    upload.start();
    return upload;
  };

  let current = start();
  return {
    abort: () => {
      aborted = true;
      return current.abort();
    },
    // 建新的 Upload：舊物件的重試次數不會歸零。新的會先向 server 問收到哪裡再續傳。
    resume: () => {
      aborted = false;
      current = start();
    },
  };
};
