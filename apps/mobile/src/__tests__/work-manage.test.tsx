import { Alert } from 'react-native';
import { fireEvent, renderRouter, screen, waitFor, within } from 'expo-router/testing-library';

import { useAuthStore } from '@/features/auth/store';

const mockStorage = new Map<string, string>();

jest.mock('expo-secure-store', () => ({
  getItemAsync: jest.fn(async (key: string) => mockStorage.get(key) ?? null),
  setItemAsync: jest.fn(async (key: string, value: string) => void mockStorage.set(key, value)),
  deleteItemAsync: jest.fn(async (key: string) => void mockStorage.delete(key)),
}));
jest.mock('react-native-safe-area-context', () => require('react-native-safe-area-context/jest/mock').default);
jest.mock('expo-video', () => ({
  useVideoPlayer: () => ({ loop: false, play: jest.fn(), pause: jest.fn() }),
  VideoView: () => null,
}));

const json = (status: number, body: unknown) =>
  new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } });

const user = { id: 'u1', email: 'amber@example.com', nickname: 'Amber', createdAt: '2026-12-09T00:00:00Z', isDesigner: true };
const makeWork = (id: string, description: string) => ({
  id,
  status: 'published',
  description,
  tags: [],
  coverUrl: `https://video.example/${id}.jpg`,
  unlisted: false,
  pinned: false,
  createdAt: '2026-12-01T00:00:00Z',
  designer: { userId: 'u1', displayName: 'Amber' },
});

// 假後端：記住每支作品的狀態，依 pinned 排序、依 filter 篩選。
let works: (ReturnType<typeof makeWork> & { durationMs?: number })[] = [];
let patchConflict = false;
let requests: { route: string; search: string; body?: unknown }[] = [];

const visible = (filter: string | null) => {
  const list = [...works].sort((a, b) => Number(b.pinned) - Number(a.pinned));
  if (filter === 'unlisted') return list.filter((w) => w.unlisted);
  if (filter === 'published') return list.filter((w) => !w.unlisted);
  return list;
};

const fetchMock = jest.fn(async (url: string, init?: RequestInit) => {
  const { pathname, searchParams, search } = new URL(url);
  const route = `${init?.method ?? 'GET'} ${pathname}`;
  const body = init?.body ? JSON.parse(init.body as string) : undefined;
  requests.push({ route, search, body });
  const patch = route.match(/^PATCH \/v1\/me\/works\/(.+)$/);
  if (patch && patchConflict) return json(409, { code: 'WORK_STATUS_CONFLICT', title: 'conflict' });
  if (patch) {
    const { draft, ...rest } = body;
    works = works.map((w) => (w.id === patch[1] ? { ...w, ...rest, ...(draft === false ? { status: 'published' } : {}) } : w));
    return json(200, works.find((w) => w.id === patch[1]));
  }
  const del = route.match(/^DELETE \/v1\/me\/works\/(.+)$/);
  if (del) {
    works = works.filter((w) => w.id !== del[1]);
    return new Response(null, { status: 204 });
  }
  switch (route) {
    case 'GET /v1/me':
      return json(200, user);
    case 'GET /v1/me/designer-application':
      return json(200, { application: null });
    case 'GET /v1/designers/u1':
      return json(200, { userId: 'u1', displayName: 'Amber', skills: ['hair'], services: [] });
    case 'GET /v1/me/works':
    case 'GET /v1/designers/u1/works':
      return json(200, { items: visible(searchParams.get('filter')) });
    default:
      return json(404, { code: 'NOT_FOUND', title: route });
  }
});

const originalFetch = global.fetch;
afterAll(() => {
  global.fetch = originalFetch;
});
beforeEach(() => {
  mockStorage.clear();
  mockStorage.set('morrow.session-token', 'tok-1');
  works = [makeWork('w1', '韓系染髮'), makeWork('w2', '霧感短髮')];
  requests = [];
  patchConflict = false;
  global.fetch = fetchMock as unknown as typeof fetch;
  useAuthStore.setState({ status: 'loading', token: null });
});

it('pins, unlists and deletes works from the manage screen', async () => {
  await renderRouter('./src/app', { initialUrl: '/me' });

  await screen.findByText('Amber');
  await fireEvent.press(screen.getByRole('button', { name: /我的設計師頁/ }));
  await fireEvent.press(await screen.findByRole('button', { name: '管理作品' }));

  expect(await screen.findByText('作品管理')).toBeTruthy();
  expect(await screen.findByLabelText('更多操作：韓系染髮')).toBeTruthy();
  expect(screen.getByLabelText('更多操作：霧感短髮')).toBeTruthy();

  // 置頂第二支
  await fireEvent.press(screen.getByLabelText('更多操作：霧感短髮'));
  await fireEvent.press(await screen.findByRole('button', { name: '置頂到個人頁最前面' }));
  await waitFor(() => expect(screen.queryByRole('button', { name: '置頂到個人頁最前面' })).toBeNull());
  expect(requests).toContainEqual(expect.objectContaining({ route: 'PATCH /v1/me/works/w2', body: { pinned: true } }));

  // 返回設計師頁：第一格是 w2，有置頂標記
  await fireEvent.press(within(screen.getByTestId('manage-screen')).getByRole('button', { name: '返回' }));
  expect(await screen.findByTestId('work-w2')).toBeTruthy();
  await waitFor(() => {
    const tiles = screen.getAllByTestId(/^work-w\d$/);
    expect(tiles[0].props.testID).toBe('work-w2');
  });
  expect(screen.getByText('置頂')).toBeTruthy();

  // 回管理頁下架第一支（w2）
  await fireEvent.press(screen.getByRole('button', { name: '管理作品' }));
  await fireEvent.press(await screen.findByLabelText('更多操作：霧感短髮'));
  await fireEvent.press(await screen.findByRole('button', { name: '下架（顧客暫時看不到）' }));
  await waitFor(() => expect(screen.queryByRole('button', { name: '下架（顧客暫時看不到）' })).toBeNull());
  expect(requests).toContainEqual(expect.objectContaining({ route: 'PATCH /v1/me/works/w2', body: { unlisted: true } }));

  await fireEvent.press(screen.getByRole('button', { name: '已下架' }));
  await waitFor(() => expect(requests.some((r) => r.route === 'GET /v1/me/works' && r.search.includes('filter=unlisted'))).toBe(true));
  expect(await screen.findByLabelText('更多操作：霧感短髮')).toBeTruthy();
  expect(screen.queryByLabelText('更多操作：韓系染髮')).toBeNull();
  await fireEvent.press(screen.getByLabelText('更多操作：霧感短髮'));

  // 刪除
  const alert = jest.spyOn(Alert, 'alert').mockImplementation(() => undefined);
  await fireEvent.press(await screen.findByRole('button', { name: '刪除作品' }));
  const buttons = alert.mock.calls[0][2]!;
  await buttons.find((b) => b.style === 'destructive')!.onPress!();
  await waitFor(() => expect(requests).toContainEqual(expect.objectContaining({ route: 'DELETE /v1/me/works/w2' })));
  alert.mockRestore();
  await waitFor(() => expect(screen.queryByLabelText('更多操作：霧感短髮')).toBeNull());
  expect(await screen.findByText('沒有符合的作品')).toBeTruthy();
});

it('keeps the sheet open and explains a status conflict', async () => {
  patchConflict = true;
  await renderRouter('./src/app', { initialUrl: '/designer/works' });

  await fireEvent.press(await screen.findByLabelText('更多操作：韓系染髮'));
  await fireEvent.press(await screen.findByRole('button', { name: '置頂到個人頁最前面' }));

  expect(await screen.findByText('作品狀態已經改變，請重新整理')).toBeTruthy();
  expect(screen.getByRole('button', { name: '置頂到個人頁最前面' })).toBeTruthy();
});

it('publishes a draft from the manage screen', async () => {
  works = [{ ...makeWork('w3', '草稿染髮'), status: 'draft', durationMs: 20_000 }];
  await renderRouter('./src/app', { initialUrl: '/designer/works' });

  expect(within(await screen.findByTestId('work-status-w3')).getByText('草稿')).toBeTruthy();
  await fireEvent.press(screen.getByLabelText('更多操作：草稿染髮'));
  const listsBefore = requests.filter((r) => r.route === 'GET /v1/me/works').length;
  await fireEvent.press(await screen.findByRole('button', { name: '發布作品' }));

  await waitFor(() => expect(requests).toContainEqual(expect.objectContaining({ route: 'PATCH /v1/me/works/w3', body: { draft: false } })));
  await waitFor(() => expect(requests.filter((r) => r.route === 'GET /v1/me/works').length).toBeGreaterThan(listsBefore));
  await waitFor(() => expect(within(screen.getByTestId('work-status-w3')).getByText('已發布')).toBeTruthy());
});
