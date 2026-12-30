import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { act, fireEvent, render, screen, waitFor } from '@testing-library/react-native';
import { Keyboard, ScrollView } from 'react-native';

import { pickVideo, type PickedVideo } from '../pickVideo';
import { UploadForm } from './UploadForm';

jest.mock('react-native-safe-area-context', () => require('react-native-safe-area-context/jest/mock').default);
// 記下每個 player 開的檔案；封面的互動在 CoverPicker.test.tsx 測。
const mockSources: string[] = [];
let mockPlayer: { currentTime: number };
jest.mock('expo-video', () => {
  const { useState } = require('react');
  return {
    useVideoPlayer: (source: string) =>
      useState(() => {
        mockSources.push(source);
        const player = { playing: false, currentTime: 0, duration: 30, addListener: () => ({ remove: () => {} }), play: () => {}, pause: () => {} };
        mockPlayer = player;
        return player;
      })[0],
    VideoView: () => null,
  };
});
jest.mock('../pickVideo', () => ({ pickVideo: jest.fn() }));

const video: PickedVideo = { uri: 'file:///v.mp4', durationMs: 30_000, width: 1080, height: 1920, sizeBytes: 5_000_000 };
const services = [{ id: 's1', name: '染髮', price: 3200, priceIsStarting: true }];

const originalFetch = global.fetch;
beforeEach(() => {
  jest.mocked(pickVideo).mockResolvedValue(video);
  mockSources.length = 0;
  global.fetch = jest.fn(async () =>
    new Response(JSON.stringify({ items: [{ id: 't1', name: '層次剪', workCount: 3 }] }), { status: 200, headers: { 'Content-Type': 'application/json' } }),
  ) as unknown as typeof fetch;
});
afterEach(() => jest.restoreAllMocks());
afterAll(() => {
  global.fetch = originalFetch;
});

type Props = Partial<React.ComponentProps<typeof UploadForm>> & Record<string, unknown>;
const renderForm = async (props: Props = {}) => {
  const onSubmit = jest.fn();
  const client = new QueryClient({ defaultOptions: { queries: { retry: false, gcTime: Infinity } } });
  await render(
    <QueryClientProvider client={client}>
      <UploadForm services={[]} submitting={false} onSubmit={onSubmit} {...(props as object)} />
    </QueryClientProvider>,
  );
  return { onSubmit };
};

const press = (name: string | RegExp) => fireEvent.press(screen.getByRole('button', { name }));
const choose = async () => {
  await press('新增影片');
  await screen.findByTestId('cover-preview');
};
// 從欄位往上找到包住它的 ScrollView。
type Node = ReturnType<typeof screen.getByLabelText>;
const scrollViewOf = (element: Node) => {
  let node: Node | null = element;
  while (node && String(node.type) !== 'RCTScrollView') {
    node = node.parent;
  }
  return node!;
};
const pickTag = async () => fireEvent.press(await screen.findByRole('button', { name: /層次剪/ }));

describe('UploadForm', () => {
  it('shows the same layout without a video, with an empty slot in place of the cover picker', async () => {
    await renderForm({ services });
    expect(screen.getByRole('button', { name: '新增影片' })).toBeTruthy();
    expect(screen.getByText('120 秒以內的直式影片')).toBeTruthy();
    expect(screen.getByRole('button', { name: '新增影片' }).props.accessibilityHint).toBe('120 秒以內的直式影片');
    expect(screen.getByLabelText('作品描述')).toBeTruthy();
    expect(screen.getByLabelText('風格標籤')).toBeTruthy();
    expect(screen.getByRole('button', { name: /關聯服務/ })).toBeTruthy();
    expect(screen.getByRole('button', { name: '發布作品' })).toBeTruthy();
    expect(screen.queryByRole('button', { name: '更換影片' })).toBeNull();
    expect(screen.queryByTestId('cover-preview')).toBeNull();
    expect(screen.getByRole('button', { name: '存草稿' })).toBeTruthy();
  });

  it('opens the picker from the empty slot', async () => {
    await renderForm();
    await press('新增影片');
    expect(pickVideo).toHaveBeenCalledTimes(1);
    await screen.findByTestId('cover-preview');
    expect(screen.queryByRole('button', { name: '新增影片' })).toBeNull();
    expect(screen.getByRole('button', { name: '更換影片' })).toBeTruthy();
  });

  it('asks for a video before publishing, ahead of the tags error, and clears it once picked', async () => {
    const { onSubmit } = await renderForm();
    await press('發布作品');
    expect(onSubmit).not.toHaveBeenCalled();
    expect(screen.getByRole('alert')).toHaveTextContent('請先選擇影片');
    expect(screen.queryByText('請選 1 到 5 個風格標籤')).toBeNull();
    await press('新增影片');
    await screen.findByTestId('cover-preview');
    expect(screen.queryByText('請先選擇影片')).toBeNull();
  });

  it('keeps the fields editable before a video is chosen', async () => {
    await renderForm();
    expect(screen.getByLabelText('作品描述').props.editable).toBe(true);
    await fireEvent.changeText(screen.getByLabelText('作品描述'), '先寫描述');
    expect(screen.getByLabelText('作品描述').props.value).toBe('先寫描述');
  });

  it('keeps the empty slot and shows the error when the video is invalid', async () => {
    jest.mocked(pickVideo).mockResolvedValue('invalid');
    await renderForm();
    await press('新增影片');
    expect(await screen.findByText('影片要是 120 秒以內的直式影片')).toBeTruthy();
    expect(screen.queryByTestId('cover-preview')).toBeNull();
    expect(screen.getByRole('button', { name: '新增影片' })).toBeTruthy();
  });

  it.each([
    ['unreadable', '影片讀取失敗，請再試一次'],
    ['too-large', '影片檔案需要在 1 GiB 以內'],
  ] as const)('shows the message for %s', async (result, message) => {
    jest.mocked(pickVideo).mockResolvedValue(result);
    await renderForm();
    await press('新增影片');
    expect(await screen.findByText(message)).toBeTruthy();
    expect(screen.queryByTestId('cover-preview')).toBeNull();
  });

  it('shows a read failure when the picker rejects', async () => {
    jest.mocked(pickVideo).mockRejectedValue(new Error('export failed'));
    await renderForm();
    await press('新增影片');
    expect(await screen.findByText('影片讀取失敗，請再試一次')).toBeTruthy();
  });

  it('resets the cover when the same video is picked again', async () => {
    const { onSubmit } = await renderForm();
    await choose();
    await fireEvent(screen.getByLabelText('封面時間'), 'layout', { nativeEvent: { layout: { width: 200 } } });
    await fireEvent(screen.getByLabelText('封面時間'), 'responderGrant', { nativeEvent: { locationX: 100 } });
    expect(screen.getByText('封面 0:15')).toBeTruthy();
    await press('更換影片');
    expect(await screen.findByText('封面 0:01')).toBeTruthy();
    await pickTag();
    await press('發布作品');
    expect(onSubmit).toHaveBeenLastCalledWith(expect.objectContaining({ coverTimeMs: 1000 }));
  });

  it('clears the missing-tags error once a tag is picked', async () => {
    await renderForm();
    await choose();
    await press('發布作品');
    expect(screen.getByText('請選 1 到 5 個風格標籤')).toBeTruthy();
    await pickTag();
    expect(screen.queryByText('請選 1 到 5 個風格標籤')).toBeNull();
  });

  it('dismisses the keyboard before opening the service sheet', async () => {
    const dismiss = jest.spyOn(Keyboard, 'dismiss');
    await renderForm({ services });
    await choose();
    await press(/關聯服務/);
    expect(dismiss).toHaveBeenCalled();
    dismiss.mockRestore();
  });

  it('keeps the empty slot when the picker is cancelled', async () => {
    jest.mocked(pickVideo).mockResolvedValue('cancelled');
    await renderForm();
    await press('新增影片');
    await waitFor(() => expect(pickVideo).toHaveBeenCalled());
    expect(screen.queryByTestId('cover-preview')).toBeNull();
    expect(screen.queryByText('影片要是 120 秒以內的直式影片')).toBeNull();
  });

  describe('while the picked video is being prepared', () => {
    const deferred = () => {
      let resolve!: (value: Awaited<ReturnType<typeof pickVideo>>) => void;
      const promise = new Promise<Awaited<ReturnType<typeof pickVideo>>>((r) => (resolve = r));
      return { promise, resolve };
    };

    // 不馬上 await：fireEvent 會等 handler 的 promise，而它要等到測試 resolve 才結束；resolve 之後再 await 回傳值，act 才不會重疊。
    const startPress = (name: string) => fireEvent.press(screen.getByRole('button', { name }));

    it('replaces the empty slot with the spinner and disables publishing until the video resolves', async () => {
      const pending = deferred();
      jest.mocked(pickVideo).mockReturnValue(pending.promise);
      await renderForm();
      void startPress('新增影片');
      expect(await screen.findByText('正在準備影片…')).toBeTruthy();
      expect(screen.getByLabelText('正在準備影片')).toBeTruthy();
      // 轉圈取代空格的內容，整個空格不能再按。
      expect(screen.queryByRole('button', { name: '新增影片' })).toBeNull();
      expect(screen.getByRole('button', { name: '發布作品' }).props.accessibilityState).toMatchObject({ disabled: true });
      await act(async () => pending.resolve(video));
      await screen.findByTestId('cover-preview');
      expect(screen.queryByText('正在準備影片…')).toBeNull();
    });

    it('hides the cover picker and disables the change button while changing the video', async () => {
      await renderForm();
      await choose();
      const pending = deferred();
      jest.mocked(pickVideo).mockReturnValueOnce(pending.promise);
      void startPress('更換影片');
      expect(await screen.findByText('正在準備影片…')).toBeTruthy();
      expect(screen.getByTestId('cover-preview', { includeHiddenElements: true })).not.toBeVisible();
      expect(screen.getByRole('button', { name: '更換影片' }).props.accessibilityState).toMatchObject({ disabled: true });
      await act(async () => pending.resolve({ ...video, uri: 'file:///w.mp4' }));
      await screen.findByTestId('cover-preview');
      expect(screen.queryByText('正在準備影片…')).toBeNull();
    });

    it('keeps the chosen cover when changing the video is cancelled', async () => {
      const { onSubmit } = await renderForm();
      await choose();
      await pickTag();
      const bar = screen.getByLabelText('封面時間');
      await fireEvent(bar, 'layout', { nativeEvent: { layout: { width: 300 } } });
      await fireEvent(bar, 'responderGrant', { nativeEvent: { locationX: 210 } });
      const pending = deferred();
      jest.mocked(pickVideo).mockReturnValueOnce(pending.promise);
      const pressing = startPress('更換影片');
      await screen.findByText('正在準備影片…');
      await act(async () => pending.resolve('cancelled'));
      await pressing;
      expect(screen.getByText('封面 0:21')).toBeTruthy();
      await press('發布作品');
      expect(onSubmit).toHaveBeenCalledWith(expect.objectContaining({ coverTimeMs: 21_000 }));
    });

    it('goes back to the choose button when cancelled', async () => {
      const pending = deferred();
      jest.mocked(pickVideo).mockReturnValue(pending.promise);
      await renderForm();
      void startPress('新增影片');
      await screen.findByText('正在準備影片…');
      await act(async () => pending.resolve('cancelled'));
      expect(screen.queryByText('正在準備影片…')).toBeNull();
      expect(screen.getByRole('button', { name: '新增影片' }).props.accessibilityState).toMatchObject({ disabled: false });
    });

    it('goes back and shows the error when the picker fails', async () => {
      const pending = deferred();
      jest.mocked(pickVideo).mockReturnValue(pending.promise);
      await renderForm();
      void startPress('新增影片');
      await screen.findByText('正在準備影片…');
      await act(async () => pending.resolve('invalid'));
      expect(screen.queryByText('正在準備影片…')).toBeNull();
      expect(screen.getByText('影片要是 120 秒以內的直式影片')).toBeTruthy();
    });
  });

  it('lets the system adjust the scroll view for the keyboard', async () => {
    await renderForm();
    await choose();

    expect(scrollViewOf(screen.getByLabelText('作品描述')).props.automaticallyAdjustKeyboardInsets).toBe(true);
  });

  it('does not scroll to the end when the keyboard shows', async () => {
    const scrollToEnd = jest.fn();
    jest.spyOn(ScrollView.prototype, 'scrollToEnd').mockImplementation(scrollToEnd);
    // jest 裡的 Keyboard 是 mock，沒有 emit：記下註冊的監聽，自己呼叫。
    const listeners: Record<string, (() => void)[]> = {};
    jest.spyOn(Keyboard, 'addListener').mockImplementation(((event: string, listener: () => void) => {
      (listeners[event] ??= []).push(listener);
      return { remove: () => {} };
    }) as never);
    const emit = (event: string) => act(async () => listeners[event]?.forEach((listener) => listener()));
    await renderForm();
    await choose();

    await emit('keyboardWillShow');
    await emit('keyboardDidShow');

    expect(scrollToEnd).not.toHaveBeenCalled();
  });

  it('previews the chosen video with the cover at 1 second', async () => {
    await renderForm();
    await choose();
    expect(mockSources).toEqual(['file:///v.mp4']);
    expect(screen.getByText('封面 0:01')).toBeTruthy();
    expect(screen.getByText('拖曳進度條選封面，停在哪一格就用哪一格。')).toBeTruthy();
    expect(screen.getByLabelText('作品描述')).toBeTruthy();
  });

  it('chooses another video, and keeps the current one when the new one is invalid', async () => {
    await renderForm();
    await choose();
    jest.mocked(pickVideo).mockResolvedValueOnce('invalid');
    await press('更換影片');
    expect(await screen.findByText('影片要是 120 秒以內的直式影片')).toBeTruthy();
    expect(screen.getByTestId('cover-preview')).toBeTruthy();
    jest.mocked(pickVideo).mockResolvedValueOnce({ ...video, uri: 'file:///w.mp4' });
    await press('更換影片');
    await waitFor(() => expect(mockSources.at(-1)).toBe('file:///w.mp4'));
    expect(screen.queryByText('影片要是 120 秒以內的直式影片')).toBeNull();
  });

  it('limits the description to 300 characters and 10 lines', async () => {
    await renderForm();
    await choose();
    const description = () => screen.getByLabelText('作品描述');
    expect(description().props.maxLength).toBe(300);
    await fireEvent.changeText(description(), 'a'.repeat(300));
    await fireEvent.changeText(description(), 'a'.repeat(301));
    expect(description().props.value).toBe('a'.repeat(300));
    await fireEvent.changeText(description(), 'x\n'.repeat(9) + 'x');
    await fireEvent.changeText(description(), 'x\n'.repeat(10) + 'x');
    expect(description().props.value).toBe('x\n'.repeat(9) + 'x');
  });

  it('hides the service row when there are no services', async () => {
    await renderForm();
    await choose();
    expect(screen.queryByText('關聯服務（選填）')).toBeNull();
  });

  it('picks a service in the sheet, and can pick none again', async () => {
    const { onSubmit } = await renderForm({ services });
    await choose();
    await press(/關聯服務/);
    await press(/染髮/);
    expect(screen.queryByRole('button', { name: '不關聯' })).toBeNull();
    await pickTag();
    await press('發布作品');
    expect(onSubmit).toHaveBeenLastCalledWith(expect.objectContaining({ serviceId: 's1' }));
    await press(/關聯服務/);
    await press('不關聯');
    await press('發布作品');
    expect(onSubmit.mock.calls.at(-1)[0].serviceId).toBeUndefined();
  });

  it('submits the whole draft', async () => {
    const { onSubmit } = await renderForm({ services });
    await choose();
    await fireEvent.changeText(screen.getByLabelText('作品描述'), '剛做完的層次剪');
    await pickTag();
    await press('發布作品');
    expect(onSubmit).toHaveBeenCalledWith({ video, coverTimeMs: 1000, description: '剛做完的層次剪', tags: ['層次剪'], draft: false });
  });

  it('saves as a draft with the draft button', async () => {
    const { onSubmit } = await renderForm();
    await choose();
    await pickTag();
    await press('存草稿');
    expect(onSubmit).toHaveBeenCalledWith(expect.objectContaining({ video, draft: true }));
  });

  it('has no draft button when editing', async () => {
    await renderForm({ initial: { coverTimeMs: 1000, description: '', tags: ['層次剪'], video: { uri: 'file:///v.mp4', durationMs: 30_000 } } });
    expect(screen.queryByRole('button', { name: '存草稿' })).toBeNull();
    expect(screen.getByRole('button', { name: '儲存變更' })).toBeTruthy();
  });

  it('submits the current position when published during playback', async () => {
    const { onSubmit } = await renderForm();
    await choose();
    await pickTag();
    await press('播放');
    mockPlayer.currentTime = 12;
    await press('發布作品');
    expect(onSubmit).toHaveBeenLastCalledWith(expect.objectContaining({ coverTimeMs: 12_000 }));
  });

  it('asks for at least one tag before submitting', async () => {
    const { onSubmit } = await renderForm();
    await choose();
    await press('發布作品');
    expect(onSubmit).not.toHaveBeenCalled();
    expect(screen.getByText('請選 1 到 5 個風格標籤')).toBeTruthy();
  });

  it('disables every field and button while submitting', async () => {
    const { rerender } = await (async () => {
      const client = new QueryClient({ defaultOptions: { queries: { retry: false, gcTime: Infinity } } });
      const view = await render(
        <QueryClientProvider client={client}>
          <UploadForm services={services} submitting={false} onSubmit={jest.fn()} />
        </QueryClientProvider>,
      );
      return {
        rerender: (props: Props) =>
          view.rerender(
            <QueryClientProvider client={client}>
              <UploadForm services={services} submitting={false} onSubmit={jest.fn()} {...props} />
            </QueryClientProvider>,
          ),
      };
    })();
    await choose();
    await pickTag();
    await rerender({ submitting: true });
    expect(screen.getByLabelText('作品描述').props.editable).toBe(false);
    expect(screen.getByLabelText('風格標籤').props.editable).toBe(false);
    for (const name of ['更換影片', '播放', '存草稿', '發布作品', /關聯服務/, /移除 層次剪/]) {
      expect(screen.getByRole('button', { name }).props.accessibilityState).toMatchObject({ disabled: true });
    }
  });

  it('shows the error on the form', async () => {
    await renderForm({ error: '只有設計師可以上傳作品' });
    await choose();
    expect(screen.getByRole('alert')).toHaveTextContent('只有設計師可以上傳作品');
  });
});

describe('edit mode', () => {
  const initial = {
    video: { uri: 'https://video.example/signed/manifest.m3u8', durationMs: 20_000 },
    coverTimeMs: 4_000,
    description: '原本的描述',
    tags: ['層次剪'],
    serviceId: 's1',
  };

  it('fills in the work and has no video picker', async () => {
    await renderForm({ initial, services });
    expect(screen.getByRole('header', { name: '編輯作品' })).toBeOnTheScreen();
    expect(screen.getByLabelText('作品描述')).toHaveDisplayValue('原本的描述');
    expect(screen.getByRole('button', { name: /關聯服務（選填）染髮/ })).toBeOnTheScreen();
    expect(screen.queryByRole('button', { name: '更換影片' })).toBeNull();
    expect(screen.queryByRole('button', { name: '新增影片' })).toBeNull();
    expect(mockSources).toEqual(['https://video.example/signed/manifest.m3u8']);
  });

  it('submits the edited fields without a video', async () => {
    const { onSubmit } = await renderForm({ initial, services });
    await fireEvent.changeText(screen.getByLabelText('作品描述'), '新的描述');
    await press('儲存變更');
    expect(onSubmit).toHaveBeenCalledWith({ coverTimeMs: 4_000, description: '新的描述', tags: ['層次剪'], serviceId: 's1' });
  });
});
