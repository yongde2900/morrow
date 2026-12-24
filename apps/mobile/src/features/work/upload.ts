import { Upload, type UploadOptions } from 'tus-js-client';

type Handlers = { onProgress: (ratio: number) => void; onSuccess: () => void; onError: (e: Error) => void };

// tus 在 React Native 把整個檔案讀成 Blob，但內建的 FileSource.close() 不會釋放它；
// React Native 的 Blob 要呼叫 close() 才會釋放原生記憶體。這裡一樣用 XHR 讀成 Blob，close() 時關掉它。
const readBlob = (uri: string) =>
  new Promise<Blob>((resolve, reject) => {
    const xhr = new XMLHttpRequest();
    xhr.responseType = 'blob';
    xhr.onload = () => resolve(xhr.response as Blob);
    xhr.onerror = reject;
    xhr.open('GET', uri);
    xhr.send();
  });

type FileReader = NonNullable<UploadOptions['fileReader']>;

// 每個 Upload 一個 reader：記下它開過的來源，讓 abort、resume、最終失敗時都能關掉 Blob
// （tus 只在成功時關，abort 為了能續傳不關）。release 之後才開好的來源也會馬上關掉。
const createBlobFileReader = () => {
  let source: { close: () => void } | undefined;
  let released = false;
  const reader: FileReader = {
    async openFile(input) {
      const { uri } = input as unknown as { uri: string };
      const blob = await readBlob(uri).catch((error: unknown) => {
        throw new Error(`tus: cannot fetch \`file.uri\` as Blob, make sure the uri is correct and accessible. ${String(error)}`);
      });
      let closed = false;
      const opened = {
        size: blob.size,
        slice: async (start: number, end: number) => ({ value: blob.slice(start, end), done: end >= blob.size }),
        // React Native 的 Blob 關第二次會丟錯，所以只關一次。close 只存在於 React Native 的 Blob，型別定義沒有列出。
        close: () => {
          if (!closed) {
            closed = true;
            (blob as Blob & { close?: () => void }).close?.();
          }
        },
      };
      source = opened;
      if (released) {
        opened.close();
      }
      return opened;
    },
  };
  return {
    reader,
    release: () => {
      released = true;
      source?.close();
    },
  };
};

const retryDelays = [0, 1000, 3000, 5000, 10000];

// startUpload 用 tus 把影片傳到 server 給的 uploadUrl。斷線時依 retryDelays 自動重試，
// 重試用完呼叫 onError，之後 resume 從 server 收到的位置續傳。
export const startUpload = (file: { uri: string; sizeBytes: number }, uploadUrl: string, handlers: Handlers) => {
  let aborted = false;

  let release = () => {};

  const start = () => {
    const blobReader = createBlobFileReader();
    release = blobReader.release;
    // React Native 版的 tus 接受 { uri }，型別定義沒有列出。
    const upload: Upload = new Upload({ uri: file.uri } as unknown as Blob, {
      uploadUrl,
      uploadSize: file.sizeBytes,
      retryDelays,
      fileReader: blobReader.reader,
      // tus 還在開檔案時 abort 不會生效（開始送出時會清掉中止旗標），所以每個請求送出前再檢查一次。
      onBeforeRequest: () => {
        if (aborted) {
          void upload.abort();
          throw new Error('upload aborted');
        }
      },
      onProgress: (sent, total) => handlers.onProgress(sent / total),
      onSuccess: () => handlers.onSuccess(),
      onError: (error) => {
        // 重試用完才會到這裡；resume 會重新開檔案，舊的 Blob 先關掉。
        blobReader.release();
        handlers.onError(error);
      },
    });
    upload.start();
    return upload;
  };

  let current = start();
  return {
    abort: () => {
      aborted = true;
      release();
      return current.abort();
    },
    // 建新的 Upload：舊物件的重試次數不會歸零。新的會先向 server 問收到哪裡再續傳。
    resume: () => {
      release();
      aborted = false;
      current = start();
    },
  };
};
