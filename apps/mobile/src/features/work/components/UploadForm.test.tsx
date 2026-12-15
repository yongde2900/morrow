import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { fireEvent, render, screen, waitFor } from '@testing-library/react-native';
import { Keyboard } from 'react-native';
import { getThumbnailAsync } from 'expo-video-thumbnails';

import { pickVideo, type PickedVideo } from '../pickVideo';
import { UploadForm } from './UploadForm';

jest.mock('react-native-safe-area-context', () => require('react-native-safe-area-context/jest/mock').default);
jest.mock('expo-video-thumbnails', () => ({ getThumbnailAsync: jest.fn() }));
jest.mock('../pickVideo', () => ({ pickVideo: jest.fn() }));

const video: PickedVideo = { uri: 'file:///v.mp4', durationMs: 30_000, width: 1080, height: 1920, sizeBytes: 5_000_000 };
const services = [{ id: 's1', name: '染髮', price: 3200, priceIsStarting: true }];

const originalFetch = global.fetch;
beforeEach(() => {
  jest.mocked(pickVideo).mockResolvedValue(video);
  jest.mocked(getThumbnailAsync).mockImplementation(async (_uri, options) => ({ uri: `file:///thumb-${options?.time}.jpg`, width: 1, height: 1 }));
  global.fetch = jest.fn(async () =>
    new Response(JSON.stringify({ items: [{ id: 't1', name: '層次剪', workCount: 3 }] }), { status: 200, headers: { 'Content-Type': 'application/json' } }),
  ) as unknown as typeof fetch;
});
afterAll(() => {
  global.fetch = originalFetch;
});

type Props = Partial<Parameters<typeof UploadForm>[0]>;
const renderForm = async (props: Props = {}) => {
  const onSubmit = jest.fn();
  const client = new QueryClient({ defaultOptions: { queries: { retry: false, gcTime: Infinity } } });
  await render(
    <QueryClientProvider client={client}>
      <UploadForm services={[]} submitting={false} onSubmit={onSubmit} {...props} />
    </QueryClientProvider>,
  );
  return { onSubmit };
};

const press = (name: string | RegExp) => fireEvent.press(screen.getByRole('button', { name }));
const choose = async () => {
  await press('選擇影片');
  await screen.findByTestId('cover-preview');
};
const pickTag = async () => fireEvent.press(await screen.findByRole('button', { name: /層次剪/ }));

describe('UploadForm', () => {
  it('starts with only the choose-video button', async () => {
    await renderForm();
    expect(screen.getByRole('button', { name: '選擇影片' })).toBeTruthy();
    expect(screen.queryByLabelText('作品描述')).toBeNull();
    expect(screen.queryByRole('button', { name: '發布作品' })).toBeNull();
    expect(screen.queryByRole('button', { name: '存草稿' })).toBeNull();
  });

  it('does not enter the form when the video is invalid', async () => {
    jest.mocked(pickVideo).mockResolvedValue('invalid');
    await renderForm();
    await press('選擇影片');
    expect(await screen.findByText('影片要是 120 秒以內的直式影片')).toBeTruthy();
    expect(screen.queryByLabelText('作品描述')).toBeNull();
  });

  it.each([
    ['unreadable', '影片讀取失敗，請再試一次'],
    ['too-large', '影片檔案需要在 1 GiB 以內'],
  ] as const)('shows the message for %s', async (result, message) => {
    jest.mocked(pickVideo).mockResolvedValue(result);
    await renderForm();
    await press('選擇影片');
    expect(await screen.findByText(message)).toBeTruthy();
    expect(screen.queryByLabelText('作品描述')).toBeNull();
  });

  it('shows a read failure when the picker rejects', async () => {
    jest.mocked(pickVideo).mockRejectedValue(new Error('export failed'));
    await renderForm();
    await press('選擇影片');
    expect(await screen.findByText('影片讀取失敗，請再試一次')).toBeTruthy();
  });

  it('resets the cover when the same video is picked again', async () => {
    await renderForm();
    await choose();
    await fireEvent(screen.getByTestId('cover-slider'), 'slidingComplete', 5000);
    await press('更換影片');
    await waitFor(() => expect(getThumbnailAsync).toHaveBeenLastCalledWith('file:///v.mp4', { time: 1000 }));
    expect(screen.getByText('封面 0:01 / 0:30')).toBeTruthy();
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

  it('stays on the choose-video button when the picker is cancelled', async () => {
    jest.mocked(pickVideo).mockResolvedValue('cancelled');
    await renderForm();
    await press('選擇影片');
    await waitFor(() => expect(pickVideo).toHaveBeenCalled());
    expect(screen.queryByLabelText('作品描述')).toBeNull();
    expect(screen.queryByText('影片要是 120 秒以內的直式影片')).toBeNull();
  });

  it('previews the frame at 1 second once a video is chosen', async () => {
    await renderForm();
    await choose();
    await waitFor(() => expect(screen.getByTestId('cover-preview').props.source).toEqual({ uri: 'file:///thumb-1000.jpg' }));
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
    await waitFor(() => expect(getThumbnailAsync).toHaveBeenCalledWith('file:///w.mp4', { time: 1000 }));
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
    expect(onSubmit).toHaveBeenCalledWith({ video, coverTimeMs: 1000, description: '剛做完的層次剪', tags: ['層次剪'] });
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
    for (const name of ['更換影片', '發布作品', /關聯服務/, /移除 層次剪/]) {
      expect(screen.getByRole('button', { name }).props.accessibilityState).toMatchObject({ disabled: true });
    }
  });

  it('shows the error on the form', async () => {
    await renderForm({ error: '只有設計師可以上傳作品' });
    await choose();
    expect(screen.getByRole('alert')).toHaveTextContent('只有設計師可以上傳作品');
  });
});
