import { act } from '@testing-library/react-native';
import { router } from 'expo-router';
import { fireEvent, renderRouter, screen, waitFor } from 'expo-router/testing-library';
import { Alert, type AlertButton } from 'react-native';

import { useAuthStore } from '@/features/auth/store';
import { startUpload } from '@/features/work/upload';

const mockStorage = new Map<string, string>();

jest.mock('expo-secure-store', () => ({
  getItemAsync: jest.fn(async (key: string) => mockStorage.get(key) ?? null),
  setItemAsync: jest.fn(async (key: string, value: string) => void mockStorage.set(key, value)),
  deleteItemAsync: jest.fn(async (key: string) => void mockStorage.delete(key)),
}));
jest.mock('react-native-safe-area-context', () => require('react-native-safe-area-context/jest/mock').default);
jest.mock('expo-image-picker', () => ({
  VideoExportPreset: { H264_1920x1080: 3 },
  launchImageLibraryAsync: jest.fn(async () => ({
    canceled: false,
    assets: [{ uri: 'file:///v.mp4', duration: 30_000, width: 1080, height: 1920, fileSize: 500 }],
  })),
}));
// player 只需要能掛事件；封面的互動在 CoverPicker.test.tsx 測。
jest.mock('expo-video', () => ({
  useVideoPlayer: () => ({ playing: false, addListener: () => ({ remove: () => {} }), pause: () => {} }),
  VideoView: () => null,
}));
jest.mock('@/features/work/upload', () => ({ startUpload: jest.fn() }));

const json = (status: number, body: unknown) =>
  new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } });

const user = { id: 'u1', email: 'amber@example.com', createdAt: '2026-12-09T00:00:00Z', isDesigner: true };

// 假後端：記住建立的作品。
let works: object[] = [];
const requests: string[] = [];
const bodies: unknown[] = [];

const fetchMock = jest.fn(async (url: string, init?: RequestInit) => {
  const route = `${init?.method ?? 'GET'} ${new URL(url).pathname}`;
  requests.push(route);
  switch (route) {
    case 'GET /v1/me':
      return json(200, user);
    case 'GET /v1/me/designer-application':
      return json(200, { application: null });
    case 'GET /v1/designers/u1':
      return json(200, { userId: 'u1', displayName: 'Amber', skills: ['hair'], services: [] });
    case 'GET /v1/style-tags':
      return json(200, { items: [{ id: 't1', name: '層次剪', workCount: 3 }] });
    case 'GET /v1/me/works':
      return json(200, { items: works });
    case 'POST /v1/me/works': {
      bodies.push(JSON.parse(init!.body as string));
      const work = { id: 'w1', status: 'processing', description: '', tags: [], createdAt: new Date().toISOString() };
      works = [work];
      return json(201, { work, uploadUrl: 'https://upload.test/w1' });
    }
    case 'DELETE /v1/me/works/w1':
      works = [];
      return new Response(null, { status: 204 });
    default:
      return json(404, { code: 'NOT_FOUND', title: route });
  }
});

const upload = { abort: jest.fn(async () => {}), resume: jest.fn() };
const handlers = () => jest.mocked(startUpload).mock.calls[0][2];

const originalFetch = global.fetch;
afterAll(() => {
  global.fetch = originalFetch;
});
beforeEach(() => {
  jest.clearAllMocks();
  jest.mocked(startUpload).mockReturnValue(upload);
  mockStorage.clear();
  mockStorage.set('morrow.session-token', 'tok-1');
  works = [];
  requests.length = 0;
  bodies.length = 0;
  global.fetch = fetchMock as unknown as typeof fetch;
  useAuthStore.setState({ status: 'loading', token: null });
});

const publish = async () => {
  await renderRouter('./src/app', { initialUrl: '/me' });
  // /v1/me 載入後才知道是設計師。
  await screen.findByText('已登入：amber@example.com');
  await fireEvent.press(screen.getByRole('button', { name: '上傳作品' }));

  await fireEvent.press(await screen.findByRole('button', { name: '選擇影片' }));
  await fireEvent.changeText(await screen.findByLabelText('作品描述'), '夏天的顏色');
  await fireEvent.press(await screen.findByRole('button', { name: /層次剪/ }));
  await fireEvent.press(screen.getByRole('button', { name: '發布作品' }));
  await waitFor(() => expect(startUpload).toHaveBeenCalled());
};

const spyAlert = () => jest.spyOn(Alert, 'alert').mockImplementation(() => {});
const alertButton = (alert: ReturnType<typeof spyAlert>, text: string) =>
  (alert.mock.calls.at(-1)![2] as AlertButton[]).find((button) => button.text === text)!;

it('publishes a work from the home screen and shows it as processing', async () => {
  await publish();

  expect(bodies).toEqual([{ sizeBytes: 500, coverTimeMs: 1000, tags: ['層次剪'], description: '夏天的顏色' }]);
  await act(() => handlers().onProgress(0.4));
  expect(screen.getByText('上傳中 40%')).toBeTruthy();
  expect(screen.getByLabelText('作品描述').props.editable).toBe(false);
  expect(screen.queryByRole('button', { name: '發布作品' })).toBeNull();

  await act(() => handlers().onSuccess());

  expect(await screen.findByText('處理中')).toBeTruthy();
  expect(screen).toHavePathname('/designers/u1');
  expect(screen.queryByLabelText('作品描述')).toBeNull();
});

// iOS 26 的整頁滑動返回會搶走進度條往右的拖曳；左緣滑動返回保留。
it('turns off the full screen swipe back on the upload screen only', async () => {
  await renderRouter('./src/app', { initialUrl: '/me' });
  await screen.findByText('已登入：amber@example.com');
  // react-native-screens 傳給原生元件的是字串。
  const swipeOff = () => screen.container.queryAll((node) => node.props.fullScreenSwipeEnabled === 'false');
  expect(swipeOff()).toHaveLength(0);

  await fireEvent.press(screen.getByRole('button', { name: '上傳作品' }));
  await screen.findByRole('button', { name: '選擇影片' });

  expect(swipeOff().length).toBeGreaterThan(0);
  expect(swipeOff().every((node) => node.props.gestureEnabled !== false)).toBe(true);
});

it('asks before leaving during an upload and cancels only when confirmed', async () => {
  const alert = spyAlert();
  await publish();

  await fireEvent.press(screen.getByRole('button', { name: '返回' }));

  expect(alert).toHaveBeenLastCalledWith('離開會取消上傳', undefined, expect.anything());
  expect(alertButton(alert, '繼續上傳').style).toBe('cancel');
  expect(screen).toHavePathname('/works/new');
  expect(upload.abort).not.toHaveBeenCalled();

  await act(() => alertButton(alert, '確定').onPress!());

  await waitFor(() => expect(screen).toHavePathname('/me'));
  expect(upload.abort).toHaveBeenCalled();
  await waitFor(() => expect(requests).toContain('DELETE /v1/me/works/w1'));
});

it('offers to resume a failed upload, and still asks before leaving', async () => {
  const alert = spyAlert();
  await publish();

  await act(() => handlers().onError(new Error('offline')));

  expect(screen.getByText('上傳沒有完成，請確認網路後再試一次')).toBeTruthy();
  await act(() => router.back());
  expect(alert).toHaveBeenCalled();
  expect(screen).toHavePathname('/works/new');

  await fireEvent.press(screen.getByRole('button', { name: '再試一次' }));
  expect(upload.resume).toHaveBeenCalled();
});

// 對話框開著時上傳剛好完成：按確定不能刪掉作品，也不能再往回一頁。
it('keeps the finished work when leave is confirmed after the upload completes', async () => {
  const alert = spyAlert();
  await publish();
  await fireEvent.press(screen.getByRole('button', { name: '返回' }));

  await act(() => handlers().onSuccess());
  await waitFor(() => expect(screen).toHavePathname('/designers/u1'));
  await act(() => alertButton(alert, '確定').onPress!());

  expect(screen).toHavePathname('/designers/u1');
  expect(requests).not.toContain('DELETE /v1/me/works/w1');
});
